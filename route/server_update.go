package route

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"opennamu/route/tool"
)

const server_update_mode = "--opennamu-update"
const server_update_check_interval = 10 * time.Minute
const server_update_retry_interval = 5 * time.Minute
const server_update_check_delay = time.Minute

var server_update_trigger = make(chan struct{}, 1)

func Trigger_server_update_check() {
	select {
	case server_update_trigger <- struct{}{}:
	default:
	}
}

func Get_server_update_binary_name() (string, error) {
	switch runtime.GOOS {
	case "linux":
		switch runtime.GOARCH {
		case "amd64":
			return "main.amd64.bin", nil
		case "arm64":
			return "main.arm64.bin", nil
		}
	case "windows":
		switch runtime.GOARCH {
		case "amd64":
			return "main.amd64.exe", nil
		case "arm64":
			return "main.arm64.exe", nil
		}
	case "darwin":
		if runtime.GOARCH == "arm64" {
			return "main.mac.arm64.bin", nil
		}
	}

	return "", fmt.Errorf("unsupported platform: %s/%s", runtime.GOOS, runtime.GOARCH)
}

func Get_server_update_url(branch string) (string, error) {
	release_tag, err := Get_update_release_tag(branch)
	if err != nil {
		return "", err
	}

	binary_name, err := Get_server_update_binary_name()
	if err != nil {
		return "", err
	}

	return "https://github.com/openNAMU/openNAMU/releases/download/" + url.PathEscape(release_tag) + "/" + binary_name, nil
}

func Get_server_update_checksum_url(binary_url string) (string, error) {
	parsed, err := url.Parse(binary_url)
	if err != nil {
		return "", err
	}
	slash := strings.LastIndex(parsed.Path, "/")
	if slash < 0 {
		return "", fmt.Errorf("invalid binary url: %s", binary_url)
	}
	parsed.Path = parsed.Path[:slash+1] + "SHA256SUMS"
	parsed.RawPath = ""
	return parsed.String(), nil
}

func Get_server_update_sha256(binary_url string) (string, error) {
	checksum_url, err := Get_server_update_checksum_url(binary_url)
	if err != nil {
		return "", err
	}

	request, err := http.NewRequest(http.MethodGet, checksum_url, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("User-Agent", "openNAMU")

	client := http.Client{Timeout: time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("checksum download failed: %s", response.Status)
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}

	parsed, err := url.Parse(binary_url)
	if err != nil {
		return "", err
	}
	binary_name := path.Base(parsed.Path)
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) < 2 {
			continue
		}
		if strings.TrimPrefix(fields[1], "*") != binary_name {
			continue
		}
		checksum := strings.ToLower(fields[0])
		if len(checksum) != 64 {
			return "", fmt.Errorf("invalid checksum for %s", binary_name)
		}
		for _, character := range checksum {
			if (character < '0' || character > '9') && (character < 'a' || character > 'f') {
				return "", fmt.Errorf("invalid checksum for %s", binary_name)
			}
		}
		return checksum, nil
	}

	return "", fmt.Errorf("checksum not found for %s", binary_name)
}

func Download_server_update(binary_url string, temporary_path string) error {
	expected_sha256, err := Get_server_update_sha256(binary_url)
	if err != nil {
		return err
	}

	request, err := http.NewRequest(http.MethodGet, binary_url, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "openNAMU")

	client := http.Client{Timeout: 10 * time.Minute}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("binary download failed: %s", response.Status)
	}

	file_data, err := os.OpenFile(temporary_path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0755)
	if err != nil {
		return err
	}
	defer file_data.Close()

	hasher := sha256.New()
	size, err := io.Copy(io.MultiWriter(file_data, hasher), response.Body)
	if err != nil {
		return err
	}
	if size == 0 {
		return fmt.Errorf("downloaded binary is empty")
	}
	if fmt.Sprintf("%x", hasher.Sum(nil)) != expected_sha256 {
		return fmt.Errorf("downloaded binary checksum mismatch")
	}

	if err := file_data.Chmod(0755); err != nil {
		return err
	}
	return file_data.Sync()
}

func Start_server_update(branch string) error {
	executable, err := Current_server_executable()
	if err != nil {
		return err
	}

	binary_url, err := Get_server_update_url(branch)
	if err != nil {
		return err
	}

	temporary, err := os.CreateTemp(filepath.Dir(executable), ".opennamu-update-*")
	if err != nil {
		return err
	}
	temporary_path := temporary.Name()
	if err := temporary.Close(); err != nil {
		os.Remove(temporary_path)
		return err
	}

	if err := Download_server_update(binary_url, temporary_path); err != nil {
		os.Remove(temporary_path)
		return err
	}

	working_dir, err := os.Getwd()
	if err != nil {
		os.Remove(temporary_path)
		return err
	}

	updater, err := Prepare_server_update_updater(executable)
	if err != nil {
		os.Remove(temporary_path)
		return err
	}

	arguments := append([]string{server_update_mode, executable, temporary_path}, os.Args[1:]...)
	command := exec.Command(updater, arguments...)
	command.Dir = working_dir
	command.Env = Server_process_environment()
	Detach_server_process(command)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		os.Remove(temporary_path)
		if updater != executable {
			os.Remove(updater)
		}
		return fmt.Errorf("start update process: %w", err)
	}
	return nil
}

func Prepare_server_update_updater(executable string) (string, error) {
	if runtime.GOOS != "windows" {
		return executable, nil
	}

	source, err := os.Open(executable)
	if err != nil {
		return "", err
	}
	defer source.Close()

	temporary, err := os.CreateTemp(filepath.Dir(executable), ".opennamu-updater-*.exe")
	if err != nil {
		return "", err
	}
	temporary_path := temporary.Name()
	if _, err := io.Copy(temporary, source); err != nil {
		temporary.Close()
		os.Remove(temporary_path)
		return "", err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		os.Remove(temporary_path)
		return "", err
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporary_path)
		return "", err
	}
	if err := os.Chmod(temporary_path, 0755); err != nil {
		os.Remove(temporary_path)
		return "", err
	}
	return temporary_path, nil
}

func Cleanup_server_update_helpers() {
	executable, err := Current_server_executable()
	if err != nil {
		return
	}
	directory := filepath.Dir(executable)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), ".opennamu-updater-") {
			_ = os.Remove(filepath.Join(directory, entry.Name()))
		}
	}
}

func Check_auto_server_update() {
	Check_auto_server_update_with_retry()
}

func Check_auto_server_update_with_retry() bool {
	db := tool.DB_shared_connect()
	defer tool.DB_close(db)

	if tool.Get_setting_value(db, "auto_update", "", "") == "" {
		return false
	}

	current_version := tool.Get_last_version()["r_ver"]
	branch := Get_version_branch(db)
	latest_version, err := Get_update_release_tag(branch)
	if err != nil {
		log.Printf("[UPDATE] automatic update check failed: %v", err)
		return true
	}
	if latest_version == "" || latest_version == current_version {
		return false
	}

	if !Begin_server_action() {
		log.Printf("[UPDATE] automatic update skipped: another server action is running")
		return false
	}

	if err := Start_server_update(branch); err != nil {
		Cancel_server_action()
		log.Printf("[UPDATE] automatic update failed: %v", err)
		return true
	}

	log.Printf("[UPDATE] automatic update: %s -> %s", current_version, latest_version)
	Schedule_server_exit()
	return false
}

func Start_auto_server_update() {
	go tool.Run_safe_goroutine("auto_server_update", func() {
		wait := server_update_check_delay
		for {
			timer := time.NewTimer(wait)
			select {
			case <-timer.C:
			case <-server_update_trigger:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
			}
			if Check_auto_server_update_with_retry() {
				wait = server_update_retry_interval
			} else {
				wait = server_update_check_interval
			}
		}
	})
}

func Run_server_update(arguments []string) int {
	if len(arguments) < 2 {
		log.Printf("server update failed: invalid arguments")
		return 1
	}

	executable := arguments[0]
	temporary_path := arguments[1]
	server_arguments := arguments[2:]

	for attempt := 0; attempt < 40; attempt++ {
		if err := os.Rename(temporary_path, executable); err == nil {
			if err := os.Chmod(executable, 0755); err != nil {
				log.Printf("server update failed: %v", err)
				return 1
			}

			working_dir, err := os.Getwd()
			if err != nil {
				log.Printf("server update failed: %v", err)
				return 1
			}

			command := exec.Command(executable, server_arguments...)
			command.Dir = working_dir
			command.Env = Server_process_environment()
			Detach_server_process(command)
			command.Stdout = os.Stdout
			command.Stderr = os.Stderr
			if err := command.Start(); err != nil {
				log.Printf("server update failed: %v", err)
				return 1
			}
			return 0
		}

		time.Sleep(250 * time.Millisecond)
	}

	os.Remove(temporary_path)
	log.Printf("server update failed: replacing binary timed out")
	return 1
}
