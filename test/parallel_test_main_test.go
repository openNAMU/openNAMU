package test

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The root test package is a single Go package, so the go test runner executes
// its tests sequentially even when the machine has many cores. TestMain splits
// the normal unfiltered run across a few child test processes. Each child gets
// its own process-global state (db_set, environment, keeper, search index), so
// the tests stay isolated while the root package finishes faster.
//
// Targeted runs (-run), listings (-list), verbose/JSON output (-v/-json),
// coverage/profile/artifact flags, benchmarks, and fuzz modes remain on the
// plain serial path so existing tooling keeps seeing the exact same behavior.
const test_shard_child_env = "OPENNAMU_TEST_SHARD_CHILD"
const test_shard_count_env = "OPENNAMU_TEST_SHARDS"
const test_shard_default_max = 16

// Shard_flag_value returns the current string value of a registered flag.
func Shard_flag_value(name string) string {
	value := flag.Lookup(name)
	if value == nil {
		return ""
	}
	return value.Value.String()
}

// Shard_serial_required reports whether the current invocation needs the
// plain single-process test path.
func Shard_serial_required() bool {
	if os.Getenv(test_shard_child_env) == "1" {
		return true
	}
	if Shard_flag_value("test.run") != "" {
		return true
	}
	if Shard_flag_value("test.list") != "" {
		return true
	}
	if value := Shard_flag_value("test.v"); value != "" && value != "false" {
		return true
	}
	for _, name := range []string{
		"test.gocoverdir",
		"test.coverprofile",
		"test.cpuprofile",
		"test.memprofile",
		"test.mutexprofile",
		"test.blockprofile",
		"test.trace",
		"test.bench",
		"test.fuzz",
		"test.fuzzworker",
	} {
		if Shard_flag_value(name) != "" && Shard_flag_value(name) != "false" {
			return true
		}
	}
	if Shard_flag_value("test.artifacts") == "true" {
		return true
	}
	return false
}

// Shard_count returns how many child processes to use. Most of the expensive
// tests spend their time waiting on locks, sleeps, and database I/O, so using a
// few processes per CPU helps; the total is capped to bound memory and disk load.
// OPENNAMU_TEST_SHARDS overrides it (1 disables sharding).
func Shard_count() int {
	if raw := strings.TrimSpace(os.Getenv(test_shard_count_env)); raw != "" {
		if count, err := strconv.Atoi(raw); err == nil && count > 0 {
			return count
		}
	}
	count := runtime.NumCPU() * 2
	if count > test_shard_default_max {
		count = test_shard_default_max
	}
	if count < 1 {
		count = 1
	}
	return count
}

// Shard_list_tests asks this test binary for the top-level test names. The
// child has the child marker set, so it takes the normal testing.M.Run path and
// prints the names without running them.
func Shard_list_tests() ([]string, error) {
	command := exec.Command(os.Args[0], "-test.list=.*")
	command.Env = append(Shard_environment_without(test_shard_child_env), test_shard_child_env+"=1")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("list tests: %w: %s", err, stderr.String())
	}

	names := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(stdout.String(), "\n") {
		name := strings.TrimSpace(line)
		if name == "" || seen[name] {
			continue
		}
		if !strings.HasPrefix(name, "Test") &&
			!strings.HasPrefix(name, "Fuzz") &&
			!strings.HasPrefix(name, "Benchmark") &&
			!strings.HasPrefix(name, "Example") {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

// Shard_environment_without copies the environment without variables that
// match one of the given prefixes.
func Shard_environment_without(prefixes ...string) []string {
	result := make([]string, 0, len(os.Environ()))
	for _, entry := range os.Environ() {
		skip := false
		for _, prefix := range prefixes {
			if entry == prefix || strings.HasPrefix(entry, prefix+"=") {
				skip = true
				break
			}
		}
		if !skip {
			result = append(result, entry)
		}
	}
	return result
}

// Shard_worker_args removes the cmd/go cache log flag (every child must not
// clobber the same file) and adds the shard's own -test.run filter.
func Shard_worker_args(pattern string) []string {
	args := make([]string, 0, len(os.Args))
	for index := 1; index < len(os.Args); index++ {
		arg := os.Args[index]
		if strings.HasPrefix(arg, "-test.testlogfile=") {
			continue
		}
		if arg == "-test.testlogfile" {
			index++
			continue
		}
		args = append(args, arg)
	}
	args = append(args, "-test.run="+pattern)
	return args
}

type test_shard_result struct {
	index  int
	output string
	err    error
}

// Shard_run runs one child test process per shard and reports failure
// output only for the shards that failed, matching the silent-on-success style
// of the normal non-verbose test command.
func Shard_run(tests []string, shard_count int) int {
	shards := make([][]string, shard_count)
	for index, name := range tests {
		shards[index%shard_count] = append(shards[index%shard_count], name)
	}

	signal_context, stop_signal := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop_signal()

	timeout := 10 * time.Minute
	if parsed, err := time.ParseDuration(Shard_flag_value("test.timeout")); err == nil && parsed > 0 {
		timeout = parsed
	}
	ctx, cancel := context.WithTimeout(signal_context, timeout)
	defer cancel()

	base_environment := Shard_environment_without(test_shard_child_env)
	child_environment := append(append([]string{}, base_environment...), test_shard_child_env+"=1")

	results := make(chan test_shard_result, shard_count)
	for index, names := range shards {
		if len(names) == 0 {
			results <- test_shard_result{index: index}
			continue
		}
		escaped := make([]string, len(names))
		for name_index, name := range names {
			escaped[name_index] = regexp.QuoteMeta(name)
		}
		pattern := "^(" + strings.Join(escaped, "|") + ")$"
		command := exec.CommandContext(ctx, os.Args[0], Shard_worker_args(pattern)...)
		command.Env = child_environment
		var output bytes.Buffer
		command.Stdout = &output
		command.Stderr = &output
		go func(shard_index int, cmd *exec.Cmd, buffer *bytes.Buffer) {
			err := cmd.Run()
			results <- test_shard_result{index: shard_index, output: buffer.String(), err: err}
		}(index, command, &output)
	}

	collected := make([]test_shard_result, 0, shard_count)
	failed := false
	for range shards {
		result := <-results
		collected = append(collected, result)
		if result.err != nil {
			failed = true
		}
	}

	switch ctx.Err() {
	case context.DeadlineExceeded:
		fmt.Fprintf(os.Stderr, "parallel test timeout after %s\n", timeout)
		failed = true
	case context.Canceled:
		fmt.Fprintln(os.Stderr, "parallel test interrupted")
		failed = true
	}

	if failed {
		sort.Slice(collected, func(left int, right int) bool {
			return collected[left].index < collected[right].index
		})
		for _, result := range collected {
			if result.err != nil {
				fmt.Fprintf(os.Stderr, "--- test shard %d failed (%v) ---\n%s\n", result.index, result.err, result.output)
			}
		}
		return 1
	}
	return 0
}

// TestMain is the package entry point. It only parallelizes the normal
// unfiltered run; every other mode delegates directly to testing.M.Run.
func TestMain(m *testing.M) {
	flag.Parse()

	if Shard_serial_required() {
		os.Exit(m.Run())
	}
	shard_count := Shard_count()
	if shard_count <= 1 || runtime.NumCPU() < 2 {
		os.Exit(m.Run())
	}

	tests, err := Shard_list_tests()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(tests) == 0 {
		os.Exit(m.Run())
	}

	os.Exit(Shard_run(tests, shard_count))
}
