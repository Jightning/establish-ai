// Package yamlstrict decodes YAML manifests, rejecting unknown keys.
//
// Manifests are hand-edited. Silently ignoring an unrecognised key turns a typo
// ("fragements:") into a template that quietly contributes nothing, which is the
// hardest possible failure to notice. Every manifest in this program is decoded
// through here so that mistake becomes a startup error instead.
package yamlstrict

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"gopkg.in/yaml.v3"
)

// Unmarshal decodes exactly one YAML document into out.
func Unmarshal(data []byte, out any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)

	if err := dec.Decode(out); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("file is empty")
		}
		return err
	}

	// A second document means the author appended content after a "---" and is
	// expecting it to take effect. It will not; say so.
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return fmt.Errorf("file contains more than one YAML document")
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}
