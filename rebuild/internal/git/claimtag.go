package git

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/format/pktline"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/sideband"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"
)

// Tag is an annotated tag on an empty blob that exists only to carry a message.
type Tag struct {
	Hash    plumbing.Hash
	objects *memory.Storage
	blob    plumbing.Hash
}

func NewClaimTag(name, message string, when time.Time) (t Tag, err error) {
	t.objects = memory.NewStorage()
	blob := t.objects.NewEncodedObject()
	blob.SetType(plumbing.BlobObject)
	if t.blob, err = t.objects.SetEncodedObject(blob); err != nil {
		return t, fmt.Errorf("gitcore: mint claim tag: store empty blob: %w", err)
	}
	tag := &object.Tag{Name: name, Message: message, TargetType: plumbing.BlobObject, Target: t.blob,
		Tagger: object.Signature{Name: "assay dispatch-claim", Email: "dispatch-claim@assay.invalid", When: when.UTC()}}
	obj := t.objects.NewEncodedObject()
	if err := tag.Encode(obj); err != nil {
		return t, fmt.Errorf("gitcore: mint claim tag: encode: %w", err)
	}
	if t.Hash, err = t.objects.SetEncodedObject(obj); err != nil {
		return t, fmt.Errorf("gitcore: mint claim tag: store tag: %w", err)
	}
	return t, nil
}

// PushReceipt says what one ref update sent and how far it came.
type PushReceipt struct {
	Ref, Old, New, Advertised    string
	PackSHA256                   string
	PackBytes, PackObjects       int
	Capabilities, Phase, Verdict string
	HTTPStatus                   int
	RequestID                    string
}

// PushTag moves a ref from old to the tag, or deletes it when tag is nil, in one compare-and-swap. A refusal by the
// server is returned as rejected; every other doubt about the outcome is an error.
func (r Remote) PushTag(ctx context.Context, ref plumbing.ReferenceName, old plumbing.Hash, tag *Tag, trace func(PushReceipt)) (rejected string, err error) {
	var to plumbing.Hash
	if tag != nil {
		to = tag.Hash
	}
	rec := PushReceipt{Ref: ref.String(), Old: old.String(), New: to.String(), Phase: "endpoint"}
	defer func() {
		rec.Verdict = "applied"
		if err != nil {
			rec.Verdict = "unverifiable"
		} else if rejected != "" {
			rec.Verdict = "rejected"
		}
		if trace != nil {
			trace(rec)
		}
	}()
	ep, err := transport.NewEndpoint(r.URL)
	if err != nil {
		return "", fmt.Errorf("gitcore: ref-update endpoint: %w", err)
	}
	cli, wire, err := pushClient(ep, &rec)
	if err != nil {
		return "", fmt.Errorf("gitcore: ref-update client: %w", err)
	}
	sess, err := cli.NewReceivePackSession(ep, r.auth())
	if err != nil {
		return "", fmt.Errorf("gitcore: receive-pack session: %w", err)
	}
	defer sess.Close()
	rec.Phase = "advertise"
	adv, err := sess.AdvertisedReferencesContext(ctx)
	if err != nil {
		return "", fmt.Errorf("gitcore: receive-pack advertise: %w", err)
	}
	rec.Advertised = adv.References[ref.String()].String()
	if !adv.Capabilities.Supports(capability.ReportStatus) {
		return "", errors.New("gitcore: receive-pack requires report-status")
	}
	req := packp.NewReferenceUpdateRequestFromCapabilities(adv.Capabilities)
	req.Commands = []*packp.Command{{Name: ref, Old: old, New: to}}
	said := listen(req, adv.Capabilities)
	if tag != nil {
		var pack bytes.Buffer
		if _, err := packfile.NewEncoder(&pack, tag.objects, false).Encode([]plumbing.Hash{to, tag.blob}, 10); err != nil {
			return "", fmt.Errorf("gitcore: receive-pack pack encode: %w", err)
		}
		rec.PackSHA256, rec.PackBytes = fmt.Sprintf("%x", sha256.Sum256(pack.Bytes())), pack.Len()
		if pack.Len() >= 12 {
			rec.PackObjects = int(binary.BigEndian.Uint32(pack.Bytes()[8:12]))
		}
		req.Packfile = io.NopCloser(&pack)
	}
	return push(ctx, sess, req, said, wire, &rec)
}

// listen asks for the server's messages, when it can send them.
func listen(req *packp.ReferenceUpdateRequest, adv *capability.List) *bytes.Buffer {
	said := &bytes.Buffer{}
	for _, band := range []capability.Capability{capability.Sideband64k, capability.Sideband} {
		if adv.Supports(band) {
			_ = req.Capabilities.Set(band)
			if adv.Supports(capability.Quiet) {
				_ = req.Capabilities.Set(capability.Quiet)
			}
			req.Progress = said
			break
		}
	}
	return said
}

func push(ctx context.Context, sess transport.ReceivePackSession, req *packp.ReferenceUpdateRequest, said *bytes.Buffer,
	wire *wireTap, rec *PushReceipt) (rejected string, err error) {
	var caps []string
	for _, c := range []capability.Capability{capability.ReportStatus, capability.Sideband64k, capability.Sideband, capability.Quiet} {
		if req.Capabilities.Supports(c) {
			caps = append(caps, string(c))
		}
	}
	rec.Capabilities, rec.Phase = strings.Join(caps, ","), "receive"
	report, err := sess.ReceivePack(ctx, req)
	failed := func(otherwise string) (string, error) {
		if err == nil {
			return "", errors.New("gitcore: receive-pack " + otherwise)
		}
		if t := remoteText(said); t != "" {
			err = fmt.Errorf("%w (remote: %s)", err, t)
		}
		return "", fmt.Errorf("gitcore: receive-pack: %w", err)
	}
	if wire != nil && wire.body != nil {
		_, drained := io.Copy(io.Discard, io.LimitReader(wire.body, maxWireAck+1))
		if closed := wire.body.Close(); drained != nil || closed != nil {
			return failed("response read failed")
		}
	}
	rec.Phase = "acknowledge"
	ref := req.Commands[0].Name
	if report == nil || report.UnpackStatus != "ok" || len(report.CommandStatuses) != 1 || report.CommandStatuses[0] == nil ||
		report.CommandStatuses[0].ReferenceName != ref || report.CommandStatuses[0].Status == "" {
		return failed("missing or mismatched acknowledgment")
	}
	status := report.CommandStatuses[0].Status
	refused := status != "ok"
	if wire != nil {
		// go-git accepts sloppier answers than a claim may rest on, so the raw bytes are read again.
		ng, reason, ok := wireAck(wire.body, req)
		if !ok {
			return "", errors.New("gitcore: receive-pack invalid or incomplete wire acknowledgment")
		}
		if reason != status {
			return "", errors.New("gitcore: receive-pack inconsistent acknowledgment")
		}
		refused = ng
	}
	if refused {
		if rejected = strings.TrimSpace(status); rejected == "" {
			rejected = "no reason given" // an empty one would read as applied
		}
		if t := remoteText(said); t != "" {
			rejected += " (remote: " + t + ")"
		}
		return rejected, nil
	}
	if err != nil {
		return failed("")
	}
	return "", nil
}

func remoteText(said *bytes.Buffer) string {
	raw := said.Bytes()
	raw = raw[:min(len(raw), 2048)]
	var lines []string
	for _, line := range strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, line))
		if line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "; ")
}

const (
	maxWireAck = 1024 * 1024
	maxAckData = 64 * 1024
)

// wireTap keeps the raw answer to a push.
type wireTap struct {
	rec  *PushReceipt
	body *tapBody
}

type tapBody struct {
	io.ReadCloser
	data     bytes.Buffer
	overflow bool
}

func (b *tapBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	keep := min(n, maxWireAck-b.data.Len())
	b.overflow = b.overflow || keep < n
	b.data.Write(p[:keep])
	return n, err
}

var requestID = regexp.MustCompile(`^[A-Za-z0-9:_.-]{0,128}$`)

func (t *wireTap) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := http.DefaultTransport.RoundTrip(req)
	if res == nil || req.Method != http.MethodPost || !strings.HasSuffix(req.URL.Path, "/git-receive-pack") {
		return res, err
	}
	t.rec.HTTPStatus = res.StatusCode
	for _, header := range []string{"X-GitHub-Request-Id", "X-Request-Id"} {
		if t.rec.RequestID == "" {
			t.rec.RequestID = res.Header.Get(header)
		}
	}
	if !requestID.MatchString(t.rec.RequestID) {
		t.rec.RequestID = "invalid"
	}
	t.body = &tapBody{ReadCloser: res.Body}
	res.Body = t.body
	return res, err
}

func pushClient(ep *transport.Endpoint, rec *PushReceipt) (transport.Transport, *wireTap, error) {
	if ep.Protocol != "http" && ep.Protocol != "https" {
		c, err := client.NewClient(ep)
		return c, nil, err
	}
	if ep.InsecureSkipTLS || len(ep.CaBundle)+len(ep.ClientCert)+len(ep.ClientKey) != 0 || ep.Proxy.URL != "" {
		return nil, nil, errors.New("gitcore: unsupported custom claim HTTP transport options")
	}
	tap := &wireTap{rec: rec}
	return githttp.NewClient(&http.Client{Transport: tap}), tap, nil
}

// demux undoes the sideband framing that caps agreed on.
func demux(caps *capability.List, r io.Reader, order ...capability.Capability) io.Reader {
	for _, c := range order {
		if !caps.Supports(c) {
			continue
		}
		if c == capability.Sideband64k {
			return sideband.NewDemuxer(sideband.Sideband64k, r)
		}
		return sideband.NewDemuxer(sideband.Sideband, r)
	}
	return r
}

// wireAck accepts exactly one well-formed report: unpack ok, then one ok or ng line for the ref, then the end.
func wireAck(body *tapBody, req *packp.ReferenceUpdateRequest) (ng bool, reason string, ok bool) {
	if body == nil || body.overflow || !bytes.HasSuffix(body.data.Bytes(), []byte("0000")) {
		return
	}
	raw := body.data.Bytes()
	if req.Capabilities.Supports(capability.Sideband64k) || req.Capabilities.Supports(capability.Sideband) {
		outer := pktline.NewScanner(bytes.NewReader(raw))
		flushed := false
		for !flushed && outer.Scan() {
			flushed = len(outer.Bytes()) == 0
		}
		if !flushed || outer.Scan() || outer.Err() != nil {
			return
		}
	}
	data, err := io.ReadAll(io.LimitReader(demux(req.Capabilities, bytes.NewReader(raw), capability.Sideband64k, capability.Sideband), maxAckData+1))
	if err != nil || len(data) > maxAckData || !bytes.HasSuffix(data, []byte("0000")) {
		return
	}
	lines := pktline.NewScanner(bytes.NewReader(data))
	if !lines.Scan() || string(lines.Bytes()) != "unpack ok\n" || !lines.Scan() {
		return
	}
	marker, ref, _ := strings.Cut(strings.TrimSuffix(string(lines.Bytes()), "\n"), " ")
	reason = "ok"
	if ng = marker == "ng"; ng {
		ref, reason, _ = strings.Cut(ref, " ")
	}
	if !ng && marker != "ok" || strings.TrimSpace(reason) == "" || ref != req.Commands[0].Name.String() {
		return
	}
	ok = lines.Scan() && len(lines.Bytes()) == 0 && !lines.Scan() && lines.Err() == nil
	return
}

// TagMessage reads one annotated tag from the server: its message and when it was made.
func (r Remote) TagMessage(ctx context.Context, tag plumbing.Hash) (message string, when time.Time, err error) {
	fail := func(what string, err error) (string, time.Time, error) {
		return "", time.Time{}, fmt.Errorf("gitcore: %s: %w", what, err)
	}
	ep, err := transport.NewEndpoint(r.URL)
	if err != nil {
		return fail("tag-payload endpoint", err)
	}
	cli, err := client.NewClient(ep)
	if err != nil {
		return fail("tag-payload client", err)
	}
	sess, err := cli.NewUploadPackSession(ep, r.auth())
	if err != nil {
		return fail("upload-pack session", err)
	}
	defer sess.Close()
	adv, err := sess.AdvertisedReferencesContext(ctx)
	if err != nil {
		return fail("upload-pack advertise", err)
	}
	req := packp.NewUploadPackRequestFromCapabilities(adv.Capabilities)
	req.Wants = []plumbing.Hash{tag}
	if adv.Capabilities.Supports(capability.Filter) {
		_ = req.Capabilities.Add(capability.Filter)
		req.Filter = packp.FilterTreeDepth(0)
	}
	if adv.Capabilities.Supports(capability.Shallow) {
		_ = req.Capabilities.Add(capability.Shallow)
		req.Depth = packp.DepthCommits(1)
	}
	resp, err := sess.UploadPack(ctx, req)
	if err != nil {
		return fail("upload-pack", err)
	}
	defer resp.Close()
	store := memory.NewStorage()
	if err := packfile.UpdateObjectStorage(store, demux(req.Capabilities, resp, capability.Sideband, capability.Sideband64k)); err != nil {
		return fail("upload-pack decode", err)
	}
	t, err := object.GetTag(store, tag)
	if err != nil {
		return fail("read tag object "+tag.String(), err)
	}
	return t.Message, t.Tagger.When, nil
}
