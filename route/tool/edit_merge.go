package tool

import (
	"strings"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// edit_merge_hunk is one changed region in the base document. base_start and
// base_end are line indexes in the base, and lines are the replacement lines.
type edit_merge_hunk struct {
	base_start int
	base_end   int
	lines      []string
}

// Edit_merge_lines performs a conservative line-based 3-way merge. It only
// merges changes whose base regions are separated by at least one unchanged
// line; touching or overlapping changes are reported as a conflict.
func Edit_merge_lines(base string, current string, mine string) (string, bool) {
	base = strings.ReplaceAll(base, "\r", "")
	current = strings.ReplaceAll(current, "\r", "")
	mine = strings.ReplaceAll(mine, "\r", "")

	if current == base {
		return mine, true
	}
	if mine == base || mine == current {
		return current, true
	}

	base_lines := strings.Split(base, "\n")
	current_lines := strings.Split(current, "\n")
	mine_lines := strings.Split(mine, "\n")

	line_runes := map[string]rune{}
	next_rune := rune(0x100)
	encode := func(lines []string) (string, bool) {
		var encoded strings.Builder
		for _, line := range lines {
			mapped, ok := line_runes[line]
			if !ok {
				if next_rune > 0x10FFFF {
					return "", false
				}
				mapped = next_rune
				line_runes[line] = mapped
				next_rune++
			}
			encoded.WriteRune(mapped)
		}
		return encoded.String(), true
	}

	encoded_base, ok := encode(base_lines)
	if !ok {
		return "", false
	}
	encoded_current, ok := encode(current_lines)
	if !ok {
		return "", false
	}
	encoded_mine, ok := encode(mine_lines)
	if !ok {
		return "", false
	}

	current_hunks := edit_merge_diff_hunks(encoded_base, encoded_current, current_lines)
	mine_hunks := edit_merge_diff_hunks(encoded_base, encoded_mine, mine_lines)

	merged_lines, ok := edit_merge_apply(base_lines, current_hunks, mine_hunks)
	if !ok {
		return "", false
	}

	return strings.Join(merged_lines, "\n"), true
}

// edit_merge_diff_hunks converts a one-rune-per-line diff into base hunks.
func edit_merge_diff_hunks(encoded_base string, encoded_target string, target_lines []string) []edit_merge_hunk {
	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(encoded_base, encoded_target, false)

	hunks := []edit_merge_hunk{}
	current := edit_merge_hunk{}
	active := false
	base_pos := 0
	target_pos := 0

	flush := func() {
		if active {
			hunks = append(hunks, current)
			current = edit_merge_hunk{}
			active = false
		}
	}

	for _, diff := range diffs {
		count := len([]rune(diff.Text))
		switch diff.Type {
		case diffmatchpatch.DiffEqual:
			flush()
			base_pos += count
			target_pos += count
		case diffmatchpatch.DiffDelete:
			if !active {
				current = edit_merge_hunk{base_start: base_pos}
				active = true
			}
			base_pos += count
			current.base_end = base_pos
		case diffmatchpatch.DiffInsert:
			if !active {
				current = edit_merge_hunk{base_start: base_pos, base_end: base_pos}
				active = true
			}
			end := target_pos + count
			if end > len(target_lines) {
				end = len(target_lines)
			}
			current.lines = append(current.lines, target_lines[target_pos:end]...)
			target_pos = end
		}
	}
	flush()

	return hunks
}

// edit_merge_apply combines two hunk lists. It returns false when the changes
// overlap, touch, or would produce an ambiguous order.
func edit_merge_apply(base_lines []string, current_hunks []edit_merge_hunk, mine_hunks []edit_merge_hunk) ([]string, bool) {
	applied := make([]edit_merge_hunk, 0, len(current_hunks)+len(mine_hunks))
	current_index := 0
	mine_index := 0

	for current_index < len(current_hunks) && mine_index < len(mine_hunks) {
		current_hunk := current_hunks[current_index]
		mine_hunk := mine_hunks[mine_index]

		if edit_merge_hunks_equal(current_hunk, mine_hunk) {
			applied = append(applied, current_hunk)
			current_index++
			mine_index++
			continue
		}
		if edit_merge_hunks_conflict(current_hunk, mine_hunk) {
			return nil, false
		}
		if current_hunk.base_start < mine_hunk.base_start {
			applied = append(applied, current_hunk)
			current_index++
		} else {
			applied = append(applied, mine_hunk)
			mine_index++
		}
	}
	applied = append(applied, current_hunks[current_index:]...)
	applied = append(applied, mine_hunks[mine_index:]...)

	merged := []string{}
	previous_end := 0
	for _, hunk := range applied {
		if hunk.base_start < previous_end || hunk.base_start > len(base_lines) || hunk.base_end > len(base_lines) {
			return nil, false
		}
		merged = append(merged, base_lines[previous_end:hunk.base_start]...)
		merged = append(merged, hunk.lines...)
		previous_end = hunk.base_end
	}
	merged = append(merged, base_lines[previous_end:]...)

	return merged, true
}

func edit_merge_hunks_equal(a edit_merge_hunk, b edit_merge_hunk) bool {
	if a.base_start != b.base_start || a.base_end != b.base_end || len(a.lines) != len(b.lines) {
		return false
	}
	for index := range a.lines {
		if a.lines[index] != b.lines[index] {
			return false
		}
	}
	return true
}

// edit_merge_hunks_conflict reports whether two hunks overlap or touch. A gap
// of at least one unchanged base line is required to merge both changes.
func edit_merge_hunks_conflict(a edit_merge_hunk, b edit_merge_hunk) bool {
	if a.base_end < b.base_start || b.base_end < a.base_start {
		return false
	}
	return true
}
