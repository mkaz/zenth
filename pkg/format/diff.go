package format

import (
	"fmt"
	"strings"
)

// Diff returns a unified diff between orig and formatted for filename.
// Returns an empty string if orig == formatted.
func Diff(filename, orig, formatted string) string {
	if orig == formatted {
		return ""
	}

	a := splitLines(orig)
	b := splitLines(formatted)
	ops := diffLines(a, b)

	const contextLines = 3
	type hunk struct {
		startA, countA int
		startB, countB int
		lines          []string
	}

	// Build hunks with 3 lines of surrounding context.
	var hunks []hunk
	n := len(ops)
	i := 0
	for i < n {
		// Find next non-equal op
		for i < n && ops[i].kind == '=' {
			i++
		}
		if i >= n {
			break
		}

		// Start hunk up to contextLines before i
		start := i - contextLines
		if start < 0 {
			start = 0
		}

		// Extend hunk across changes separated by <= 2*contextLines equal lines
		end := i
		for end < n {
			if ops[end].kind != '=' {
				end++
				continue
			}
			// Count consecutive equal ops
			eqStart := end
			for end < n && ops[end].kind == '=' {
				end++
			}
			if end >= n {
				// Trailing equal ops: include at most contextLines
				if end-eqStart > contextLines {
					end = eqStart + contextLines
				}
				break
			}
			if end-eqStart > 2*contextLines {
				end = eqStart + contextLines
				break
			}
		}

		var h hunk
		aLine := ops[start].aIdx + 1
		bLine := ops[start].bIdx + 1
		h.startA = aLine
		h.startB = bLine
		for k := start; k < end; k++ {
			op := ops[k]
			switch op.kind {
			case '=':
				h.lines = append(h.lines, " "+op.text)
				h.countA++
				h.countB++
			case '-':
				h.lines = append(h.lines, "-"+op.text)
				h.countA++
			case '+':
				h.lines = append(h.lines, "+"+op.text)
				h.countB++
			}
		}
		if h.countA == 0 {
			h.startA--
		}
		if h.countB == 0 {
			h.startB--
		}
		hunks = append(hunks, h)
		i = end
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s.orig\n", filename)
	fmt.Fprintf(&sb, "+++ %s\n", filename)
	for _, h := range hunks {
		fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", h.startA, h.countA, h.startB, h.countB)
		for _, line := range h.lines {
			sb.WriteString(line)
			if !strings.HasSuffix(line, "\n") {
				sb.WriteString("\n\\ No newline at end of file\n")
			}
		}
	}
	return sb.String()
}

type diffOp struct {
	kind byte // '=', '-', '+'
	text string
	aIdx int
	bIdx int
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	raw := strings.SplitAfter(s, "\n")
	if len(raw) > 0 && raw[len(raw)-1] == "" {
		raw = raw[:len(raw)-1]
	}
	return raw
}

// diffLines computes a minimal line-level edit script using LCS dynamic programming
// (with common prefix/suffix trimming for speed on large files).
func diffLines(a, b []string) []diffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]
	m, n := len(midA), len(midB)

	// Build LCS table on the differing middle slices.
	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if midA[i] == midB[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	ops := make([]diffOp, 0, len(a)+len(b))
	for i := 0; i < prefix; i++ {
		ops = append(ops, diffOp{kind: '=', text: a[i], aIdx: i, bIdx: i})
	}

	i, j := 0, 0
	for i < m || j < n {
		if i < m && j < n && midA[i] == midB[j] {
			ops = append(ops, diffOp{kind: '=', text: midA[i], aIdx: prefix + i, bIdx: prefix + j})
			i++
			j++
		} else if i < m && (j >= n || dp[i+1][j] >= dp[i][j+1]) {
			ops = append(ops, diffOp{kind: '-', text: midA[i], aIdx: prefix + i, bIdx: prefix + j})
			i++
		} else {
			ops = append(ops, diffOp{kind: '+', text: midB[j], aIdx: prefix + i, bIdx: prefix + j})
			j++
		}
	}

	for k := 0; k < suffix; k++ {
		ai := len(a) - suffix + k
		bi := len(b) - suffix + k
		ops = append(ops, diffOp{kind: '=', text: a[ai], aIdx: ai, bIdx: bi})
	}
	return ops
}
