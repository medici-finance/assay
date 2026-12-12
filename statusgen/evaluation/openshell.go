package evaluation

import "encoding/json/v2"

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
	err := json.Unmarshal(raw, &p, json.RejectUnknownMembers(true))
	return p, err
}

// DecodeOpenShellEnrollment decodes repository data separately from the untrusted result.
func DecodeOpenShellEnrollment(raw []byte) (OpenShellEnrollment, error) {
	var e OpenShellEnrollment
	err := json.Unmarshal(raw, &e, json.RejectUnknownMembers(true))
	return e, err
}
