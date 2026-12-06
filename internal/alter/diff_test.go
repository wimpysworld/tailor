package alter

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDiffUnifiedFormatting covers T1: unified hunk formatting, CRLF vs LF
// visibility, and missing trailing newline markers on the public diff output contract.
func TestDiffUnifiedFormatting(t *testing.T) {
	makeNumbered := func(n int) []string {
		lines := make([]string, n)
		for i := range n {
			lines[i] = fmt.Sprintf("line %d\n", i+1)
		}
		return lines
	}

	multiOld := makeNumbered(15)
	multiNew := append([]string(nil), multiOld...)
	multiNew[1] = "line 2 changed\n"
	multiNew[13] = "line 14 changed\n"

	mergedOld := makeNumbered(10)
	mergedNew := append([]string(nil), mergedOld...)
	mergedNew[1] = "line 2 changed\n"
	mergedNew[8] = "line 9 changed\n"

	tests := []struct {
		name     string
		filePath string
		oldBytes []byte
		newBytes []byte
		wantDiff string
		wantSkip string
	}{
		{
			name:     "identical bytes fast path",
			filePath: "just/go.just",
			oldBytes: []byte("same\ncontent\n"),
			newBytes: []byte("same\ncontent\n"),
			wantDiff: "",
		},
		{
			name:     "identical bytes above line cap still fast-path match",
			filePath: "big.txt",
			oldBytes: bytes.Repeat([]byte("a\n"), maxDiffLines+10),
			newBytes: bytes.Repeat([]byte("a\n"), maxDiffLines+10),
			wantDiff: "",
		},
		{
			name:     "single hunk replacement",
			filePath: ".golangci.yml",
			oldBytes: []byte("a\nb\nc\n"),
			newBytes: []byte("a\nx\nc\n"),
			wantDiff: strings.Join([]string{
				"--- a/.golangci.yml",
				"+++ b/.golangci.yml (tailor)",
				"@@ -1,3 +1,3 @@",
				" a",
				"-b",
				"+x",
				" c",
			}, "\n") + "\n",
		},
		{
			name:     "multiple hunks separated by more than six context lines",
			filePath: "Makefile",
			oldBytes: []byte(strings.Join(multiOld, "")),
			newBytes: []byte(strings.Join(multiNew, "")),
			wantDiff: strings.Join([]string{
				"--- a/Makefile",
				"+++ b/Makefile (tailor)",
				"@@ -1,5 +1,5 @@",
				" line 1",
				"-line 2",
				"+line 2 changed",
				" line 3",
				" line 4",
				" line 5",
				"@@ -11,5 +11,5 @@",
				" line 11",
				" line 12",
				" line 13",
				"-line 14",
				"+line 14 changed",
				" line 15",
			}, "\n") + "\n",
		},
		{
			name:     "two changes with six equal lines merge into one hunk",
			filePath: "merged.txt",
			oldBytes: []byte(strings.Join(mergedOld, "")),
			newBytes: []byte(strings.Join(mergedNew, "")),
			wantDiff: strings.Join([]string{
				"--- a/merged.txt",
				"+++ b/merged.txt (tailor)",
				"@@ -1,10 +1,10 @@",
				" line 1",
				"-line 2",
				"+line 2 changed",
				" line 3",
				" line 4",
				" line 5",
				" line 6",
				" line 7",
				" line 8",
				"-line 9",
				"+line 9 changed",
				" line 10",
			}, "\n") + "\n",
		},
		{
			name:     "pure insert from empty file",
			filePath: "empty.txt",
			oldBytes: nil,
			newBytes: []byte("first\nsecond\n"),
			wantDiff: strings.Join([]string{
				"--- a/empty.txt",
				"+++ b/empty.txt (tailor)",
				"@@ -0,0 +1,2 @@",
				"+first",
				"+second",
			}, "\n") + "\n",
		},
		{
			name:     "pure delete to empty file",
			filePath: "empty.txt",
			oldBytes: []byte("first\nsecond\n"),
			newBytes: nil,
			wantDiff: strings.Join([]string{
				"--- a/empty.txt",
				"+++ b/empty.txt (tailor)",
				"@@ -1,2 +0,0 @@",
				"-first",
				"-second",
			}, "\n") + "\n",
		},
		{
			name:     "CRLF vs LF difference stays visible as escaped CR",
			filePath: "crlf.txt",
			oldBytes: []byte("alpha\r\nbeta\r\n"),
			newBytes: []byte("alpha\nbeta\n"),
			wantDiff: strings.Join([]string{
				"--- a/crlf.txt",
				"+++ b/crlf.txt (tailor)",
				"@@ -1,2 +1,2 @@",
				`-alpha\x0d`,
				`-beta\x0d`,
				"+alpha",
				"+beta",
			}, "\n") + "\n",
		},
		{
			name:     "missing trailing newline on old side only",
			filePath: "eof.txt",
			oldBytes: []byte("a\nb"),
			newBytes: []byte("a\nb\n"),
			wantDiff: strings.Join([]string{
				"--- a/eof.txt",
				"+++ b/eof.txt (tailor)",
				"@@ -1,2 +1,2 @@",
				" a",
				"-b",
				`\ No newline at end of file`,
				"+b",
			}, "\n") + "\n",
		},
		{
			name:     "missing trailing newline on new side only",
			filePath: "eof.txt",
			oldBytes: []byte("a\nb\n"),
			newBytes: []byte("a\nb"),
			wantDiff: strings.Join([]string{
				"--- a/eof.txt",
				"+++ b/eof.txt (tailor)",
				"@@ -1,2 +1,2 @@",
				" a",
				"-b",
				"+b",
				`\ No newline at end of file`,
			}, "\n") + "\n",
		},
		{
			name:     "missing trailing newline on both sides when last line differs",
			filePath: "eof.txt",
			oldBytes: []byte("a\nb"),
			newBytes: []byte("a\nc"),
			wantDiff: strings.Join([]string{
				"--- a/eof.txt",
				"+++ b/eof.txt (tailor)",
				"@@ -1,2 +1,2 @@",
				" a",
				"-b",
				`\ No newline at end of file`,
				"+c",
				`\ No newline at end of file`,
			}, "\n") + "\n",
		},
		{
			name:     "missing trailing newline on both sides when last line is shared context",
			filePath: "eof.txt",
			oldBytes: []byte("x\nb"),
			newBytes: []byte("y\nb"),
			wantDiff: strings.Join([]string{
				"--- a/eof.txt",
				"+++ b/eof.txt (tailor)",
				"@@ -1,2 +1,2 @@",
				"-x",
				"+y",
				" b",
				`\ No newline at end of file`,
			}, "\n") + "\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotDiff, gotSkip := unifiedDiff(tc.filePath, tc.oldBytes, tc.newBytes)
			if gotSkip != tc.wantSkip {
				t.Fatalf("skip = %q, want %q", gotSkip, tc.wantSkip)
			}
			if gotDiff != tc.wantDiff {
				t.Fatalf("diff mismatch:\ngot:\n%s\nwant:\n%s", gotDiff, tc.wantDiff)
			}
		})
	}
}

// TestDiffBounds covers T2: edit-distance cap (length-delta pre-check and
// same-length differing lines), line cap, input size cap, and sanitised output cap.
func TestDiffBounds(t *testing.T) {
	makeUniqueLines := func(prefix string, count int) []byte {
		var b strings.Builder
		for i := range count {
			fmt.Fprintf(&b, "%s-%d\n", prefix, i)
		}
		return []byte(b.String())
	}

	// 400 lines of 700 ESC bytes each: 280,400 input bytes (< 1 MiB), 400 lines
	// (< maxDiffLines), edit distance 401 (< maxEditDistance), but escaping each
	// ESC to \x1b expands the diff body to ~1.12 MiB (> maxDiffOutputBytes).
	escLine := strings.Repeat("\x1b", 700) + "\n"
	expandedOld := []byte(strings.Repeat(escLine, 400))

	tests := []struct {
		name     string
		oldBytes []byte
		newBytes []byte
		wantSkip string
	}{
		{
			name:     "old input exceeds 1 MiB size limit",
			oldBytes: bytes.Repeat([]byte("a"), managedInspectionLimit+1),
			newBytes: []byte("a\n"),
			wantSkip: diffSkipSizeLimit,
		},
		{
			name:     "new input exceeds 1 MiB size limit",
			oldBytes: []byte("a\n"),
			newBytes: bytes.Repeat([]byte("a"), managedInspectionLimit+1),
			wantSkip: diffSkipSizeLimit,
		},
		{
			name:     "line count exceeds maxDiffLines",
			oldBytes: bytes.Repeat([]byte("a\n"), maxDiffLines+1),
			newBytes: []byte("b\n"),
			wantSkip: diffSkipLineLimit,
		},
		{
			name:     "line count at exact maxDiffLines succeeds when within edit distance",
			oldBytes: bytes.Repeat([]byte("a\n"), maxDiffLines),
			newBytes: append(bytes.Repeat([]byte("a\n"), maxDiffLines-1), []byte("b\n")...),
			wantSkip: "",
		},
		{
			name:     "length-delta pre-check rejects delta above maxEditDistance",
			oldBytes: nil,
			newBytes: makeUniqueLines("n", maxEditDistance+1),
			wantSkip: diffSkipEditDistance,
		},
		{
			name:     "same-length differing lines exceeding maxEditDistance",
			oldBytes: makeUniqueLines("old", maxEditDistance/2+1),
			newBytes: makeUniqueLines("new", maxEditDistance/2+1),
			wantSkip: diffSkipEditDistance,
		},
		{
			name:     "exact maxEditDistance succeeds",
			oldBytes: makeUniqueLines("old", maxEditDistance/2),
			newBytes: makeUniqueLines("new", maxEditDistance/2),
			wantSkip: "",
		},
		{
			name:     "sanitised output expansion exceeds 1 MiB cap",
			oldBytes: expandedOld,
			newBytes: []byte("clean\n"),
			wantSkip: diffSkipOutputLimit,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotDiff, gotSkip := unifiedDiff("bounded.txt", tc.oldBytes, tc.newBytes)
			if gotSkip != tc.wantSkip {
				t.Fatalf("skip = %q, want %q", gotSkip, tc.wantSkip)
			}
			if tc.wantSkip != "" {
				if gotDiff != "" {
					t.Fatalf("expected empty diff on skip %q, got %d bytes", tc.wantSkip, len(gotDiff))
				}
			} else {
				if gotDiff == "" {
					t.Fatal("expected non-empty diff within bounds")
				}
				if len(gotDiff) > maxDiffOutputBytes {
					t.Fatalf("diff size %d exceeds maxDiffOutputBytes %d", len(gotDiff), maxDiffOutputBytes)
				}
			}
		})
	}
}

// TestDiffSafetyAndSanitization covers T3: binary NUL and invalid UTF-8 rejection
// on either side, terminal control/bidi escaping across headers, body lines, and
// skip/omitted notices, and rooted inspection skip mapping.
func TestDiffSafetyAndSanitization(t *testing.T) {
	t.Run("binary and invalid UTF-8 rejection", func(t *testing.T) {
		tests := []struct {
			name     string
			oldBytes []byte
			newBytes []byte
			wantSkip string
		}{
			{"NUL in old", []byte("ok\x00bin\n"), []byte("ok\n"), diffSkipBinary},
			{"NUL in new", []byte("ok\n"), []byte("ok\x00bin\n"), diffSkipBinary},
			{"invalid UTF-8 in old", []byte{0xff, 0xfe, '\n'}, []byte("ok\n"), diffSkipInvalidUTF8},
			{"invalid UTF-8 in new", []byte("ok\n"), []byte{0x80, '\n'}, diffSkipInvalidUTF8},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				gotDiff, gotSkip := unifiedDiff("file.txt", tc.oldBytes, tc.newBytes)
				if gotDiff != "" || gotSkip != tc.wantSkip {
					t.Fatalf("unifiedDiff = (%q, %q), want (\"\", %q)", gotDiff, gotSkip, tc.wantSkip)
				}
			})
		}
	})

	t.Run("control and bidi characters escaped on every emitted line", func(t *testing.T) {
		maliciousPath := "dir/\x1b[31mred\u202e.yml"
		oldBytes := []byte("keep\x1b[32m\nold\rvalue\u202e\n")
		newBytes := []byte("keep\x1b[32m\nnew\x1b[1mvalue\u2066\n")

		gotDiff, gotSkip := unifiedDiff(maliciousPath, oldBytes, newBytes)
		if gotSkip != "" {
			t.Fatalf("unexpected skip: %q", gotSkip)
		}
		for _, raw := range []string{"\x1b", "\r", "\u202e", "\u2066"} {
			if strings.Contains(gotDiff, raw) {
				t.Fatalf("unsanitized control/bidi %q leaked into diff:\n%s", raw, gotDiff)
			}
		}
		for _, escaped := range []string{
			`--- a/dir/\x1b[31mred\u202e.yml`,
			`+++ b/dir/\x1b[31mred\u202e.yml (tailor)`,
			` keep\x1b[32m`,
			`-old\x0dvalue\u202e`,
			`+new\x1b[1mvalue\u2066`,
		} {
			if !strings.Contains(gotDiff, escaped) {
				t.Fatalf("expected escaped line %q in diff:\n%s", escaped, gotDiff)
			}
		}

		// Verify skip and omitted notice helpers escape control/bidi characters
		// and exercise all 11 fixed non-secret skip categories.
		allSkipReasons := []string{
			diffSkipBinary,
			diffSkipInvalidUTF8,
			diffSkipSizeLimit,
			diffSkipLineLimit,
			diffSkipOutputLimit,
			diffSkipEditDistance,
			diffSkipUnreadable,
			diffSkipChangedDuringInspection,
			diffSkipGoDiscovery,
			diffSkipTemplateRender,
			diffSkipGitHubMetadata,
		}
		for _, reason := range allSkipReasons {
			line := formatDiffSkippedLine(maliciousPath, reason)
			if strings.ContainsAny(line, "\x1b\r\u202e") {
				t.Fatalf("unsanitized skip notice: %q", line)
			}
			want := `diff skipped for dir/\x1b[31mred\u202e.yml: ` + reason
			if line != want {
				t.Fatalf("skip notice = %q, want %q", line, want)
			}
		}

		omitted := formatDiffOmittedLine(".envrc\x1b[31m", "local direnv file differs\u202e")
		wantOmitted := `diff omitted for .envrc\x1b[31m: local direnv file differs\u202e`
		if omitted != wantOmitted {
			t.Fatalf("omitted notice = %q, want %q", omitted, wantOmitted)
		}
	})

	t.Run("rooted inspection maps size, changed, and unreadable causes", func(t *testing.T) {
		if got := mapManagedInspectionSkipReason(managedInspectCauseSizeLimit); got != diffSkipSizeLimit {
			t.Fatalf("size limit mapping = %q, want %q", got, diffSkipSizeLimit)
		}
		if got := mapManagedInspectionSkipReason(managedInspectCauseChanged); got != diffSkipChangedDuringInspection {
			t.Fatalf("changed mapping = %q, want %q", got, diffSkipChangedDuringInspection)
		}
		if got := mapManagedInspectionSkipReason("the file or a parent is a symlink"); got != diffSkipUnreadable {
			t.Fatalf("symlink mapping = %q, want %q", got, diffSkipUnreadable)
		}

		dir := t.TempDir()
		external := t.TempDir()
		writeManagedTestFile(t, dir, "ok.yml", []byte("a\n"))
		writeManagedTestFile(t, dir, "huge.yml", bytes.Repeat([]byte("x"), managedInspectionLimit+1))
		writeManagedTestFile(t, external, "secret.yml", []byte("secret\n"))
		managedSymlinkOrSkip(t, filepath.Join(external, "secret.yml"), filepath.Join(dir, "link.yml"))

		root, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = root.Close() }()

		gotDiff, gotSkip := diffFileFromRoot(root, "ok.yml", []byte("b\n"))
		if gotSkip != "" || !strings.Contains(gotDiff, "-a\n+b\n") {
			t.Fatalf("diffFileFromRoot(ok.yml) = (%q, %q)", gotDiff, gotSkip)
		}
		if gotDiff, gotSkip := diffFileFromRoot(root, "huge.yml", []byte("b\n")); gotDiff != "" || gotSkip != diffSkipSizeLimit {
			t.Fatalf("diffFileFromRoot(huge.yml) = (%q, %q), want skip %q", gotDiff, gotSkip, diffSkipSizeLimit)
		}
		if gotDiff, gotSkip := diffFileFromRoot(root, "link.yml", []byte("b\n")); gotDiff != "" || gotSkip != diffSkipUnreadable {
			t.Fatalf("diffFileFromRoot(link.yml) = (%q, %q), want skip %q", gotDiff, gotSkip, diffSkipUnreadable)
		}
	})
}
