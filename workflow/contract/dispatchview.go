package contract

import (
	"encoding/json"
	"fmt"

	"github.com/medici-finance/assay/statusgen/board"
)

// DispatchEffect is one effect the instance declares for a node.
type DispatchEffect struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

// DispatchView is what a dispatcher needs to know about one node of an instance: the report of
// `instance validate`, the assignment, and the node with its role packet. It is a projection. It
// authorizes nothing, and State other than checked-clean means the rest must not be relied on.
type DispatchView struct {
	State             string             `json:"state"` // checked-clean | checked-failed | could-not-check
	Findings          []string           `json:"findings"`
	Instance          string             `json:"instance"`
	Work              string             `json:"work"`
	Cell              string             `json:"cell"`
	ContractDigest    string             `json:"contract-digest"`
	AcceptanceVersion uint64             `json:"acceptance-version"`
	PolicyRevision    string             `json:"policy-revision"`
	Budget            string             `json:"budget"`
	Backend           string             `json:"backend"`
	Generation        uint64             `json:"generation"`
	Eligibility       *board.Eligibility `json:"eligibility,omitempty"`
	EligibilityGap    string             `json:"eligibility-could-not-check,omitempty"`
	Node              string             `json:"node"`
	Role              string             `json:"role"`
	Attempt           string             `json:"attempt"`
	Effects           []DispatchEffect   `json:"effects"`
	Outputs           []string           `json:"outputs"` // the bound pattern node's
	Packet            json.RawMessage    `json:"packet,omitempty"`
	PacketGap         string             `json:"packet-could-not-check,omitempty"`
}

// ReadDispatchView validates the instance in file for cell and projects node. observed holds the
// dependency fingerprints as they are now, by dependency ref.
func ReadDispatchView(file, root, cell, node string, observed map[string]string) (DispatchView, error) {
	rep, inst, pattern := readInstanceFile(instanceValidateOptions{File: file, Root: root, Cell: cell})
	v := DispatchView{State: rep.State, Findings: []string{}, Effects: []DispatchEffect{}, Outputs: []string{}}
	for _, f := range append(rep.Findings, rep.CouldNotCheck...) {
		v.Findings = append(v.Findings, f.String())
	}
	if rep.State != "checked-clean" {
		return v, nil
	}
	v.Instance, v.Work, v.Cell, v.ContractDigest = rep.InstanceID, rep.Work, rep.Cell, rep.ContractDigest
	v.Eligibility, v.EligibilityGap = rep.Eligibility, rep.EligibilityGap
	v.AcceptanceVersion, v.PolicyRevision, v.Budget = uint64(inst.Acceptance.Version), inst.Policy.Revision, inst.Budget.Ref
	v.Backend, v.Generation = inst.Assignment.Backend, uint64(inst.Assignment.Generation)
	n, ok := findNode(inst, node)
	if !ok {
		return DispatchView{}, fmt.Errorf("instance %s has no node %s", v.Instance, node)
	}
	v.Node, v.Role = n.ID, n.Role
	for _, e := range n.Effects {
		v.Effects = append(v.Effects, DispatchEffect(e))
	}
	for _, p := range pattern.Nodes {
		if p.ID == n.Node {
			v.Outputs = append(v.Outputs, p.Outputs...)
		}
	}
	pkt, err := projectPacket(inst, node, observed)
	if err != nil {
		v.PacketGap = err.Error()
		return v, nil
	}
	v.Attempt = pkt.Attempt
	v.Packet, err = json.Marshal(pkt)
	return v, err
}
