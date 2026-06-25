package main

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"time"

	_ "image/jpeg"
	_ "image/png"
)

const name = "redactable"
const version = "0.0.1dev"

var usageTemplate = template.Must(template.New("Usage").Parse(usageTemplateString))

func check(err error, msg string) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", msg, err)
		os.Exit(1)
	}
}

func checkNotExists(filename string) {
	_, err := os.Stat(filename)
	if !os.IsNotExist(err) {
		fail(fmt.Sprintf("Output file %q already exists, specify -f to overwrite.", filename))
	}
}

func fail(msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func usage() {
	usageTemplate.Execute(os.Stdout, struct{ Name, Version string }{name, version})
	os.Exit(0)
}

// checkLooksRandom fail()s if all bytes of the provided key are identical
// (e.g. all zeros).
func checkLooksRandom(k Key) {
	for i := 1; i < len(k); i++ {
		if k[0] != k[i] {
			return
		}
	}
	fail("Critical PRNG failure: All key bytes are identical. Please report this. IT IS NOT SAFE TO USE THIS SOFTWARE UNTIL THE CAUSE FOR THIS IS IDENTIFIED AND RESOLVED.")
}

func main() {
	// flag.Parse() requires flags to come before arguments and isn't great with
	// subcommands, so we parse flags manually.

	flagOverwrite := false
	var args []string

	for _, arg := range os.Args[1:] {
		switch arg {
		case "-f", "--force":
			flagOverwrite = true
		case "-h", "--help":
			usage()
		case "":
			// ignore
		default:
			if arg[0] == '-' {
				fail(fmt.Sprintf("Unknown flag %q. Try --help", arg))
			}
			args = append(args, arg)
		}
	}

	if len(args) == 0 {
		fail("No subcommand specified. Try --help.")
	}

	subcommand := args[0]
	args = args[1:]

	switch subcommand {
	case "create":
		if len(args) != 1 {
			fail("'create' subcommand expects exactly 1 argument. Try --help.")
		}
		cmdCreate(args[0], flagOverwrite)
	case "redact":
		if len(args) != 3 {
			fail("'redact' subcommand expects exactly 3 arguments. Try --help.")
		}
		cmdRedact(args[0], args[1], args[2], flagOverwrite)
	case "hash":
		if len(args) != 1 {
			fail("'hash' subcommand expects exactly 1 argument. Try --help.")
		}
		cmdHash(args[0])
	case "show", "view", "verify":
		if len(args) != 1 {
			fail("'view' subcommand expects exactly 1 argument. Try --help.")
		}
		cmdView(args[0], false)
	case "json":
		if len(args) != 1 {
			fail("'json' subcommand expects exactly 1 argument. Try --help.")
		}
		cmdView(args[0], true)
	case "roundTripTest":
		if len(args) != 1 {
			fail("round trip test requires one file name (input image). WARNING: Overwrites files, meant for testing.")
		}
		cmdRoundTripTest(args[0])
	case "help":
		usage()
	default:
		fail(fmt.Sprintf("Unknown subcommand %q. Try --help.", subcommand))
	}
}

// TODO: Proof support (blockchains and/or RFC 3161 timestamps).
//       - "add-proof" command and --proof option for 'create'
//       - proofs must be copied during redaction
//       - JSON & report adjustments
// TODO: Code cleanup.

func cmdCreate(inputFileName string, overwrite bool) Hash {
	outputFileName := strings.TrimSuffix(inputFileName, filepath.Ext(inputFileName)) + ".redactable.zip"
	if !overwrite {
		checkNotExists(outputFileName)
	}

	m, err := HashableImageFromFile(inputFileName)
	check(err, "Failed to load input image")

	var rootKey Key
	_, err = rand.Read(rootKey[:])
	check(err, "Failed to obtain secure randomness for root key")
	checkLooksRandom(rootKey)

	nodes := NewInMemoryNodeStorage()
	h := Hasher{*m, nodes}
	nodes.addNodeKey(h.Root(), rootKey)

	if h.NodeType(h.Root()) != AreaSolid {
		fail("Original image contains transparent pixels (which is not allowed)")
	}

	hash, err := h.Hash()
	check(err, "Failed to hash image")
	fmt.Printf("Redactable Hash of %s: R%v\n", outputFileName, hash)

	zf, err := os.Create(outputFileName)
	check(err, "Failed to create output file")
	zw := zip.NewWriter(zf)

	iw, err := zw.CreateHeader(&zip.FileHeader{Name: "image.png", Method: zip.Store})
	check(err, "Failed to create image inside ZIP file")
	check(m.Write(iw), "Failed to write output image.")

	nw, err := NodesToZIP(zw)
	check(err, "Failed to create node data file inside ZIP file")
	check(nw.addNodeKey(h.Root(), rootKey), "Failed to write key to node data file")

	iw, err = zw.CreateHeader(&zip.FileHeader{Name: "hash.txt", Method: zip.Store})
	check(err, "Failed to create hash file inside ZIP file")

	_, err = iw.Write([]byte("R" + hash.String()))
	check(err, "Failed to write hash file.")

	iw, err = zw.CreateHeader(&zip.FileHeader{Name: "hash-version.txt", Method: zip.Store})
	check(err, "Failed to create version file inside ZIP file")
	_, err = iw.Write([]byte(versionCode))
	check(err, "Failed to write version file.")

	check(zw.Close(), "Failed to finalize ZIP file")
	check(zf.Close(), "Failed to close output file")

	return hash
}

func cmdHash(filename string) Hash {
	h, err := HashZIP(filename, nil)
	check(err, "Failed to verify redactable file")
	fmt.Printf("Redactable Hash of %s: R%v\n", filename, h)
	return h
}

func fileSHA256(filename string) string {
	f, err := os.Open(filename)
	check(err, "Failed to open redactable file for hashing")
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		check(err, "Failed hash redactable file")
	}

	return fmt.Sprintf("%x", h.Sum(nil))
}

func cmdView(filename string, jsonOnly bool) {
	var imagedataBase64 bytes.Buffer
	imageDataWriter := base64.NewEncoder(base64.StdEncoding, &imagedataBase64)
	h, err := HashZIP(filename, imageDataWriter)
	imageDataWriter.Close()
	check(err, "Failed to verify redactable file")

	fields := make(map[string]string)
	fields["rhash"] = "R" + h.String()
	fields["filename"] = filename
	fields["time"] = time.Now().Format(time.RFC3339)
	fields["verifier"] = fmt.Sprintf("%s version %s", name, version)
	out := struct {
		Fields    map[string]string `json:"fields"`
		Imagedata string            `json:"imagedata"`
	}{
		fields,
		imagedataBase64.String(),
	}
	j, err := json.MarshalIndent(out, "", "  ")
	check(err, "Failed to generate JSON")

	if jsonOnly {
		os.Stdout.Write(j)
		return
	}

	f, err := ioutil.TempFile("", "redactable-hash-view-*.html")
	check(err, "Failed to create report file")
	report := strings.Replace(reportHTML, "__JSON_DATA__PLACEHOLDER__", string(j), 1)
	_, err = f.Write([]byte(report))
	check(err, "Failed to write report file")
	reportPath := f.Name()
	check(f.Close(), "Failed to close report file")
	fmt.Printf("Report generated. You can find it in:\n%s\n", reportPath)
	// TODO: Open browser.
}

func cmdRoundTripTest(filename string) {
	// Create initial redactable file.
	hash := cmdCreate(filename+".png", true)

	// Verify initial redactable file.
	oHash := cmdHash(filename + ".redactable.zip")
	if hash != oHash {
		fail("hash mismatch between initial hash generation and verification pass")
	}

	// Create redacted file.
	cmdRedact(filename+".redactable.zip", filename+"-redacted.png", filename+".redacted.zip", true)

	// Verify redacted file.
	redHash := cmdHash(filename + ".redacted.zip")
	if hash != redHash {
		fail("hash mismatch between original and redacted version")
	}
}
