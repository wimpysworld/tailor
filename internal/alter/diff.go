package alter

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/wimpysworld/tailor/internal/termtext"
)

const (
	maxDiffLines       = 16384
	maxEditDistance    = 1024
	maxDiffOutputBytes = 1 << 20
	diffContextLines   = 3
	maxDiffTraceLen    = (maxEditDistance + 1) * (maxEditDistance + 2) / 2
)

const (
	diffSkipBinary                  = "binary content"
	diffSkipInvalidUTF8             = "invalid UTF-8"
	diffSkipSizeLimit               = "size limit exceeded"
	diffSkipLineLimit               = "line limit exceeded"
	diffSkipOutputLimit             = "diff output limit exceeded"
	diffSkipEditDistance            = "edit distance limit exceeded"
	diffSkipUnreadable              = "file unreadable"
	diffSkipChangedDuringInspection = "file changed during inspection"
	diffSkipGoDiscovery             = "Go discovery failed"
	diffSkipTemplateRender          = "template render failed"
	diffSkipGitHubMetadata          = "GitHub metadata unavailable"
)

type diffOpKind uint8

const (
	diffOpEqual diffOpKind = iota
	diffOpDelete
	diffOpInsert
)

type diffOp struct {
	kind   diffOpKind
	oldIdx int
	newIdx int
}

type diffHunkRange struct {
	start int
	end   int
}

func sanitizeDiffLine(line string) string {
	return termtext.EscapeControlText(line)
}

func formatDiffSkippedLine(filePath, reason string) string {
	return sanitizeDiffLine(fmt.Sprintf("diff skipped for %s: %s", filePath, reason))
}

func formatDiffOmittedLine(filePath, message string) string {
	return sanitizeDiffLine(fmt.Sprintf("diff omitted for %s: %s", filePath, message))
}

func mapManagedInspectionSkipReason(cause string) string {
	switch cause {
	case managedInspectCauseSizeLimit:
		return diffSkipSizeLimit
	case managedInspectCauseChanged:
		return diffSkipChangedDuringInspection
	default:
		return diffSkipUnreadable
	}
}

func diffFileFromRoot(root *os.Root, filePath string, templateBytes []byte) (string, string) {
	localBytes, cause := readManagedInspectionFromRoot(root, filePath)
	if cause != "" {
		return "", mapManagedInspectionSkipReason(cause)
	}
	return unifiedDiff(filePath, localBytes, templateBytes)
}

func unifiedDiff(filePath string, oldBytes, newBytes []byte) (string, string) {
	if len(oldBytes) > managedInspectionLimit || len(newBytes) > managedInspectionLimit {
		return "", diffSkipSizeLimit
	}
	if bytes.Equal(oldBytes, newBytes) {
		return "", ""
	}
	if bytes.IndexByte(oldBytes, 0) >= 0 || bytes.IndexByte(newBytes, 0) >= 0 {
		return "", diffSkipBinary
	}
	if !utf8.Valid(oldBytes) || !utf8.Valid(newBytes) {
		return "", diffSkipInvalidUTF8
	}

	oldLines, ok := splitDiffLines(oldBytes)
	if !ok {
		return "", diffSkipLineLimit
	}
	newLines, ok := splitDiffLines(newBytes)
	if !ok {
		return "", diffSkipLineLimit
	}

	delta := len(oldLines) - len(newLines)
	if delta < 0 {
		delta = -delta
	}
	if delta > maxEditDistance {
		return "", diffSkipEditDistance
	}

	oldIDs, newIDs := internDiffLines(oldLines, newLines)
	ops, ok := myersDiff(oldIDs, newIDs)
	if !ok {
		return "", diffSkipEditDistance
	}

	hunks := groupDiffHunks(ops)
	if len(hunks) == 0 {
		return "", ""
	}

	var buf strings.Builder
	if !appendDiffLine(&buf, "--- a/"+filePath) {
		return "", diffSkipOutputLimit
	}
	if !appendDiffLine(&buf, "+++ b/"+filePath+" (tailor)") {
		return "", diffSkipOutputLimit
	}

	for _, h := range hunks {
		first := ops[h.start]
		oldStartIdx := first.oldIdx
		newStartIdx := first.newIdx
		oldCount := 0
		newCount := 0
		for _, op := range ops[h.start:h.end] {
			switch op.kind {
			case diffOpEqual:
				oldCount++
				newCount++
			case diffOpDelete:
				oldCount++
			case diffOpInsert:
				newCount++
			}
		}

		oldStart := oldStartIdx + 1
		if oldCount == 0 {
			oldStart = oldStartIdx
		}
		newStart := newStartIdx + 1
		if newCount == 0 {
			newStart = newStartIdx
		}
		if !appendDiffLine(&buf, fmt.Sprintf("@@ -%d,%d +%d,%d @@", oldStart, oldCount, newStart, newCount)) {
			return "", diffSkipOutputLimit
		}

		for _, op := range ops[h.start:h.end] {
			var raw string
			var prefix string
			switch op.kind {
			case diffOpEqual:
				raw = oldLines[op.oldIdx]
				prefix = " "
			case diffOpDelete:
				raw = oldLines[op.oldIdx]
				prefix = "-"
			case diffOpInsert:
				raw = newLines[op.newIdx]
				prefix = "+"
			}
			line, hasLF := strings.CutSuffix(raw, "\n")
			if !appendDiffLine(&buf, prefix+line) {
				return "", diffSkipOutputLimit
			}
			if !hasLF {
				if !appendDiffLine(&buf, `\ No newline at end of file`) {
					return "", diffSkipOutputLimit
				}
			}
		}
	}

	return buf.String(), ""
}

func appendDiffLine(buf *strings.Builder, line string) bool {
	sanitized := sanitizeDiffLine(line)
	if buf.Len()+len(sanitized)+1 > maxDiffOutputBytes {
		return false
	}
	buf.WriteString(sanitized)
	buf.WriteByte('\n')
	return true
}

func splitDiffLines(data []byte) ([]string, bool) {
	if len(data) == 0 {
		return nil, true
	}
	lineCount := bytes.Count(data, []byte{'\n'})
	if data[len(data)-1] != '\n' {
		lineCount++
	}
	if lineCount > maxDiffLines {
		return nil, false
	}

	text := string(data)
	lines := make([]string, 0, lineCount)
	start := 0
	for start < len(text) {
		idx := strings.IndexByte(text[start:], '\n')
		if idx < 0 {
			lines = append(lines, text[start:])
			break
		}
		end := start + idx + 1
		lines = append(lines, text[start:end])
		start = end
	}
	return lines, true
}

func internDiffLines(oldLines, newLines []string) ([]uint32, []uint32) {
	table := make(map[string]uint32, len(oldLines)+len(newLines))
	var nextID uint32
	intern := func(lines []string) []uint32 {
		ids := make([]uint32, len(lines))
		for i, line := range lines {
			id, ok := table[line]
			if !ok {
				id = nextID
				nextID++
				table[line] = id
			}
			ids[i] = id
		}
		return ids
	}
	return intern(oldLines), intern(newLines)
}

func diffTraceRowOffset(d int) int {
	return d * (d + 1) / 2
}

// myersDiff computes a shortest edit script bounded by maxEditDistance using a
// triangular int32 trace that stores only the d+1 reachable diagonals per step.
func myersDiff(oldIDs, newIDs []uint32) ([]diffOp, bool) {
	n := len(oldIDs)
	m := len(newIDs)
	if n > maxDiffLines || m > maxDiffLines {
		return nil, false
	}
	delta := n - m
	if delta < 0 {
		delta = -delta
	}
	if delta > maxEditDistance {
		return nil, false
	}

	// Triangular trace indexed by diffTraceRowOffset(d) + (k+d)/2.
	trace := make([]int32, 0, min(136, maxDiffTraceLen))
	x := 0
	y := 0
	for x < n && y < m && oldIDs[x] == newIDs[y] {
		x++
		y++
	}
	trace = append(trace, int32(x)) // #nosec G115 -- x <= maxDiffLines

	foundD := -1
	if x == n && y == m {
		foundD = 0
	}

	for d := 1; foundD < 0 && d <= maxEditDistance; d++ {
		prevStart := diffTraceRowOffset(d - 1)
		currStart := diffTraceRowOffset(d)
		need := currStart + d + 1
		if need > cap(trace) {
			newCap := min(max(cap(trace)*2, need), maxDiffTraceLen)
			grown := make([]int32, len(trace), newCap)
			copy(grown, trace)
			trace = grown
		}
		prevRow := trace[prevStart:currStart]
		for i := range d + 1 {
			k := 2*i - d
			if i == 0 || (i != d && prevRow[i-1] < prevRow[i]) {
				x = int(prevRow[i])
			} else {
				x = int(prevRow[i-1]) + 1
			}
			y = x - k
			for x < n && y < m && oldIDs[x] == newIDs[y] {
				x++
				y++
			}
			trace = append(trace, int32(x)) // #nosec G115 -- x <= maxDiffLines+maxEditDistance
			if x == n && y == m {
				foundD = d
				break
			}
		}
	}

	if foundD < 0 {
		return nil, false
	}

	ops := make([]diffOp, 0, max(n, m)+foundD)
	x = n
	y = m
	for d := foundD; d > 0; d-- {
		prevStart := diffTraceRowOffset(d - 1)
		currStart := diffTraceRowOffset(d)
		prevRow := trace[prevStart:currStart]
		k := x - y
		i := (k + d) / 2

		var prevK int
		var prevX int
		var isInsert bool
		if i == 0 || (i != d && prevRow[i-1] < prevRow[i]) {
			prevK = k + 1
			prevX = int(prevRow[i])
			isInsert = true
		} else {
			prevK = k - 1
			prevX = int(prevRow[i-1])
			isInsert = false
		}
		prevY := prevX - prevK

		xMid := prevX
		yMid := prevY
		if isInsert {
			yMid++
		} else {
			xMid++
		}
		for x > xMid && y > yMid {
			x--
			y--
			ops = append(ops, diffOp{kind: diffOpEqual, oldIdx: x, newIdx: y})
		}
		if isInsert {
			ops = append(ops, diffOp{kind: diffOpInsert, oldIdx: prevX, newIdx: prevY})
		} else {
			ops = append(ops, diffOp{kind: diffOpDelete, oldIdx: prevX, newIdx: prevY})
		}
		x = prevX
		y = prevY
	}
	for x > 0 && y > 0 {
		x--
		y--
		ops = append(ops, diffOp{kind: diffOpEqual, oldIdx: x, newIdx: y})
	}
	slices.Reverse(ops)
	return ops, true
}

func groupDiffHunks(ops []diffOp) []diffHunkRange {
	var hunks []diffHunkRange
	i := 0
	for i < len(ops) {
		if ops[i].kind == diffOpEqual {
			i++
			continue
		}
		hunkStart := max(0, i-diffContextLines)
		lastChange := i
		i++
		for i < len(ops) {
			if ops[i].kind != diffOpEqual {
				lastChange = i
				i++
				continue
			}
			eqStart := i
			for i < len(ops) && ops[i].kind == diffOpEqual {
				i++
			}
			if i == len(ops) || i-eqStart > 2*diffContextLines {
				break
			}
		}
		hunkEnd := min(len(ops), lastChange+1+diffContextLines)
		hunks = append(hunks, diffHunkRange{start: hunkStart, end: hunkEnd})
	}
	return hunks
}
