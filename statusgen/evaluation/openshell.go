package evaluation

import (
	"errors"
	"strconv"
)

// OpenShellObservation is an unsigned result. It is never a witness record.
type OpenShellObservation struct {
	Schema   string `json:"schema"`
	Revision string `json:"revision"`
	Producer string `json:"producer"`
	Row      int    `json:"row"`
	Consumer string `json:"consumer"`
	Command  string `json:"command_sha256"`
	Bundle   string `json:"bundle_sha256"`
	Output   string `json:"output"`
	Artifact string `json:"artifact_sha256"`
	Observed int64  `json:"observed_at"`
	Expires  int64  `json:"expires_at"`
	Image    string `json:"image"`
}

// OpenShellEnrollment binds a pilot check to a producer and consumer in the repository.
type OpenShellEnrollment struct {
	Schema       string `json:"schema"`
	Namespace    string `json:"namespace"`
	Producer     string `json:"producer"`
	ProducerPath string `json:"producer_path"`
	Consumer     string `json:"consumer"`
	ConsumerPath string `json:"consumer_path"`
	Row          int    `json:"row"`
	Class        string `json:"class"`
	Command      string `json:"command_sha256"`
	Output       string `json:"output"`
}

// DecodeOpenShellObservation reads the closed wire shape. Pickup checks its values against main.
func DecodeOpenShellObservation(raw []byte) (OpenShellObservation, error) {
	var p OpenShellObservation
	err := decodeOpenShellFields(raw, &p.Row, map[string]*string{
		"schema": &p.Schema, "revision": &p.Revision, "producer": &p.Producer, "consumer": &p.Consumer,
		"command_sha256": &p.Command, "bundle_sha256": &p.Bundle, "output": &p.Output,
		"artifact_sha256": &p.Artifact, "image": &p.Image,
	}, map[string]*int64{"observed_at": &p.Observed, "expires_at": &p.Expires})
	return p, err
}

// DecodeOpenShellEnrollment decodes repository data separately from the untrusted result.
func DecodeOpenShellEnrollment(raw []byte) (OpenShellEnrollment, error) {
	var e OpenShellEnrollment
	err := decodeOpenShellFields(raw, &e.Row, map[string]*string{
		"schema": &e.Schema, "namespace": &e.Namespace, "producer": &e.Producer, "producer_path": &e.ProducerPath,
		"consumer": &e.Consumer, "consumer_path": &e.ConsumerPath, "class": &e.Class,
		"command_sha256": &e.Command, "output": &e.Output,
	}, nil)
	return e, err
}

// Use the same strict JSON reader as witness records. Each name is required
// exactly once, so a matching field count plus typed reads rejects extra keys.
func decodeOpenShellFields(raw []byte, row *int, text map[string]*string, times map[string]*int64) error {
	value, err := decodeJSON(raw)
	if err != nil {
		return err
	}
	obj, ok := value.(map[string]any)
	if !ok || len(obj) != 1+len(text)+len(times) {
		return errors.New("unexpected OpenShell fields")
	}
	number, ok := obj["row"].(jsonNumber)
	if !ok {
		return errors.New("expected numeric OpenShell row")
	}
	if *row, err = strconv.Atoi(string(number)); err != nil {
		return err
	}
	for key, dst := range text {
		if *dst, err = jsonStringField(obj, key); err != nil {
			return err
		}
	}
	for key, dst := range times {
		number, ok := obj[key].(jsonNumber)
		if !ok {
			return errors.New("expected numeric OpenShell timestamp")
		}
		if *dst, err = strconv.ParseInt(string(number), 10, 64); err != nil {
			return err
		}
	}
	return nil
}
