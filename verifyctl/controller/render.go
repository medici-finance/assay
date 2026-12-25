package controller

import (
	"context"
	"encoding/json"
	"path"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/medici-finance/assay/verifyctl/api/v1alpha1"
	"github.com/medici-finance/assay/verifyctl/credit"
	"github.com/medici-finance/assay/verifyctl/staged"
	"github.com/medici-finance/assay/verifyctl/token"
)

const (
	labelComponent = "app.kubernetes.io/component"
	labelRun       = "verify.assay.dev/run"
	labelRunUID    = "verify.assay.dev/run-uid"
	annPrefix      = "verify.assay.dev/"
	componentStage = "verify-stage"
	componentCheck = "verify-witness"
	runnerUID      = 1000
	// tokenSecretType marks Secrets that only the controller may create.
	tokenSecretType corev1.SecretType = "verify.assay.dev/source-token"
)

// Config is everything site-specific about where and how Jobs run.
type Config struct {
	Namespace             string
	StageServiceAccount   string
	WitnessServiceAccount string
	SourceBaseURL         string
	Tokens                SourceTokens // nil: sources are fetched without a credential
	GitHubAPI             string       // where the source container ends its tokens
	PullSecret            string
	GoProxy               string
	GoSumDB               string
	StorageClass          string
	StorageSize           string
	ProbeTargets          []string
	Repos                 []string // the only repositories a check may read
	MaxActive             int
	StageDeadline         time.Duration
	Backoff               time.Duration // first retry delay; doubles
	InputRetry            time.Duration // maxTries bounds how often
}

// tokenName is the Secret with a try's source tokens. The admission policy knows this form.
func tokenName(run *v1alpha1.VerifyRun) string { return tryName(run) + "-stage-source" }

// tokenSecret holds one token per source, under the source's directory name. It belongs
// to the run, so the cluster deletes it even if the run disappears while we are down.
func (c Config) tokenSecret(run *v1alpha1.VerifyRun, tokens map[string]string) *corev1.Secret {
	meta := c.objectMeta(run, "-stage-source", componentStage)
	meta.OwnerReferences = []metav1.OwnerReference{{APIVersion: v1alpha1.GroupVersion.String(), Kind: "VerifyRun", Name: run.Name, UID: run.UID}}
	return &corev1.Secret{ObjectMeta: meta, Type: tokenSecretType, Immutable: new(true), StringData: tokens}
}

func priorityClass(p credit.Purpose) string {
	switch p {
	case credit.Postmerge, credit.PostmergeBase:
		return "verify-postmerge"
	case credit.Drift:
		return "verify-drift"
	case credit.BackfillBase, credit.BackfillMain:
		return "verify-backfill"
	}
	return "verify-premerge"
}

// SourceTokens mints a credential that can read one repository.
type SourceTokens interface {
	Mint(ctx context.Context, repo string, want token.Permissions) (token.Token, error)
}

func tryName(run *v1alpha1.VerifyRun) string {
	return run.Name + "-" + strconv.Itoa(int(run.Status.Try))
}

// objectMeta names and labels one object of a try. Jobs are bound to their run by
// label, not by ownerReference, and the controller collects them by that label. The
// container lists and component labels are the older runner's; the entrypoints are not.
func (c Config) objectMeta(run *v1alpha1.VerifyRun, suffix, component string) metav1.ObjectMeta {
	sources, _ := json.Marshal(run.Spec.Sources)
	return metav1.ObjectMeta{
		Name: tryName(run) + suffix, Namespace: c.Namespace,
		Labels: map[string]string{
			"app.kubernetes.io/name": "verify-runner", labelComponent: component,
			labelRun: run.Name, labelRunUID: string(run.UID),
		},
		Annotations: map[string]string{
			annPrefix + "spec-digest": run.Spec.SpecDigest, annPrefix + "image": run.Spec.Image,
			annPrefix + "sources": string(sources), annPrefix + "staged-digest": run.Status.StagedDigest,
		},
	}
}

func (c Config) pvc(run *v1alpha1.VerifyRun) *corev1.PersistentVolumeClaim {
	p := &corev1.PersistentVolumeClaim{ObjectMeta: c.objectMeta(run, "", componentStage)}
	p.Spec.AccessModes = []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce}
	p.Spec.Resources.Requests = corev1.ResourceList{corev1.ResourceStorage: resource.MustParse(c.StorageSize)}
	if c.StorageClass != "" {
		p.Spec.StorageClassName = &c.StorageClass
	}
	return p
}

// job is the shape both Jobs share: one attempt, no token, the restricted pod setting.
func (c Config) job(run *v1alpha1.VerifyRun, suffix, component, account string, deadline time.Duration) *batchv1.Job {
	meta := c.objectMeta(run, suffix, component)
	pod := corev1.PodSpec{
		RestartPolicy:                corev1.RestartPolicyNever,
		ServiceAccountName:           account,
		AutomountServiceAccountToken: new(false),
		EnableServiceLinks:           new(false),
		PriorityClassName:            priorityClass(run.Spec.Purpose),
		SecurityContext: &corev1.PodSecurityContext{
			RunAsNonRoot: new(true), RunAsUser: new(int64(runnerUID)), RunAsGroup: new(int64(runnerUID)), FSGroup: new(int64(runnerUID)),
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		Volumes: []corev1.Volume{{Name: "stage", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: tryName(run), ReadOnly: component == componentCheck}}}},
	}
	if c.PullSecret != "" {
		pod.ImagePullSecrets = []corev1.LocalObjectReference{{Name: c.PullSecret}}
	}
	return &batchv1.Job{ObjectMeta: meta, Spec: batchv1.JobSpec{
		BackoffLimit:          new(int32(0)), // the controller owns retries
		ActiveDeadlineSeconds: new(int64(deadline / time.Second)),
		// Long enough to outlive a controller outage; the controller deletes the Job itself.
		TTLSecondsAfterFinished: new(int32(24 * 3600)),
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: meta.Labels, Annotations: meta.Annotations}, Spec: pod},
	}}
}

func container(run *v1alpha1.VerifyRun, name, cpu, memory string, command []string) corev1.Container {
	return corev1.Container{
		Name: name, Image: run.Spec.Image, Command: literal(command),
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: new(false), ReadOnlyRootFilesystem: new(true), RunAsNonRoot: new(true),
			Capabilities:   &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse("256Mi")},
			Limits:   corev1.ResourceList{corev1.ResourceMemory: resource.MustParse(memory)},
		},
	}
}

// literal stops the kubelet from expanding $(NAME) and $$ in a check's own words.
func literal(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.ReplaceAll(s, "$", "$$")
	}
	return out
}

func emptyDir(name, size string, medium corev1.StorageMedium) corev1.Volume {
	q := resource.MustParse(size)
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{Medium: medium, SizeLimit: &q}}}
}

func env(kv ...string) []corev1.EnvVar {
	var out []corev1.EnvVar
	for i := 0; i < len(kv); i += 2 {
		out = append(out, corev1.EnvVar{Name: kv[i], Value: strings.ReplaceAll(kv[i+1], "$", "$$")})
	}
	return out
}

// stageJob fetches the exact commits (source, the only container with a credential)
// and then the declared modules (cache). Neither runs anything from the sources.
func (c Config) stageJob(run *v1alpha1.VerifyRun) *batchv1.Job {
	src := []string{staged.Helper, "source", "--base-url=" + c.SourceBaseURL}
	if c.Tokens != nil {
		src = append(src, "--revoke-at="+c.GitHubAPI)
	}
	mods := []string{staged.Helper, "cache"}
	for i, s := range run.Spec.Check.Sources {
		name := path.Base(s.Path)
		src = append(src, "--source="+s.Repo+"@"+run.Spec.Sources[i].Commit+"="+name)
		for _, m := range s.Modules {
			mods = append(mods, "--module="+path.Join(name, m))
		}
	}
	// A fixture always comes from the delivery head, so the base run reads the same file.
	subject := run.Spec.Check.Sources[0].Repo + "@" + run.Spec.Delivery.Head + "="
	for _, f := range run.Spec.Check.Fixtures {
		src = append(src, "--fixture="+subject+f.Name+":"+strings.TrimPrefix(f.Ref, "git:"))
	}
	stage := corev1.VolumeMount{Name: "stage", MountPath: staged.Volume}

	source := container(run, "source", "100m", "1Gi", src)
	source.VolumeMounts = []corev1.VolumeMount{stage}
	cache := container(run, "cache", "250m", "4Gi", mods)
	cache.VolumeMounts = []corev1.VolumeMount{stage, {Name: "tmp", MountPath: "/tmp"}}
	cache.Env = env("HOME", "/tmp", "GOPROXY", c.GoProxy, "GOSUMDB", c.GoSumDB)

	job := c.job(run, "-stage", componentStage, c.StageServiceAccount, c.StageDeadline)
	pod := &job.Spec.Template.Spec
	pod.Volumes = append(pod.Volumes, emptyDir("tmp", "4Gi", ""))
	if c.Tokens != nil {
		pod.Volumes = append(pod.Volumes, corev1.Volume{Name: "source-credential",
			VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: tokenName(run)}}})
		source.VolumeMounts = append(source.VolumeMounts, corev1.VolumeMount{Name: "source-credential", MountPath: staged.CredentialDir, ReadOnly: true})
	}
	pod.InitContainers, pod.Containers = []corev1.Container{source}, []corev1.Container{cache}
	return job
}

// witnessGrace is the time a witness Pod gets for scheduling and seeding, on top of
// the check's own timeout.
const witnessGrace = 10 * time.Minute

// witnessJob runs the check itself; compareJob runs the command its output is compared to.
func (c Config) witnessJob(run *v1alpha1.VerifyRun) *batchv1.Job {
	return c.commandJob(run, "-witness", run.Spec.Check.Run.Argv)
}

func (c Config) compareJob(run *v1alpha1.VerifyRun) *batchv1.Job {
	return c.commandJob(run, "-compare", run.Spec.Check.Expect.Output.CompareTo.Argv)
}

// commandJob seeds the workspace and then runs argv directly, with no wrapper,
// network, credential or service-account token.
func (c Config) commandJob(run *v1alpha1.VerifyRun, suffix string, argv []string) *batchv1.Job {
	spec := run.Spec
	seedCmd := []string{staged.Helper, "seed", "--digest=" + run.Status.StagedDigest}
	for _, t := range c.ProbeTargets {
		seedCmd = append(seedCmd, "--probe="+t)
	}
	work := corev1.VolumeMount{Name: "work", MountPath: staged.Workspace}
	seed := container(run, "seed", "100m", "512Mi", seedCmd)
	seed.VolumeMounts = []corev1.VolumeMount{{Name: "stage", MountPath: staged.Volume, ReadOnly: true}, work}

	cpu, memory := "500m", "4Gi"
	if v := spec.Check.Run.Resources["cpu"]; v != "" {
		cpu = v
	}
	if v := spec.Check.Run.Resources["memory"]; v != "" {
		memory = v
	}
	witness := container(run, "witness", cpu, memory, argv)
	witness.WorkingDir = spec.Check.Sources[0].Path
	witness.VolumeMounts = []corev1.VolumeMount{work,
		{Name: "stage", MountPath: "/cache/mod", SubPath: staged.Mod, ReadOnly: true},
		{Name: "home", MountPath: "/verify-home"}, {Name: "tmp", MountPath: "/tmp"}}
	if len(spec.Check.Fixtures) > 0 {
		witness.VolumeMounts = append(witness.VolumeMounts, corev1.VolumeMount{Name: "stage", MountPath: "/fixtures", SubPath: staged.Fixtures, ReadOnly: true})
	}
	witness.Env = env("HOME", "/verify-home", "GOPROXY", "off", "GOTOOLCHAIN", "local", "GOMODCACHE", "/cache/mod", "GOFLAGS", "-mod=readonly")
	if spec.Check.Discriminates == "guard" {
		// Any other check is proven by failing at the base. Given these it could compare
		// them with its own HEAD, which does just that and proves nothing.
		witness.Env = append(witness.Env, env("DELIVERY_BASE", spec.Delivery.Base, "DELIVERY_HEAD", spec.Delivery.Head)...)
	}
	for _, k := range sortedKeys(spec.Check.Run.Env) {
		witness.Env = append(witness.Env, env(k, spec.Check.Run.Env[k])...)
	}

	job := c.job(run, suffix, componentCheck, c.WitnessServiceAccount, spec.Check.Run.Timeout.Duration+witnessGrace)
	pod := &job.Spec.Template.Spec
	pod.DNSPolicy = corev1.DNSNone
	pod.DNSConfig = &corev1.PodDNSConfig{Nameservers: []string{"127.0.0.1"}}
	pod.Volumes = append(pod.Volumes, emptyDir("work", "5Gi", ""), emptyDir("home", "5Gi", ""), emptyDir("tmp", "2Gi", corev1.StorageMediumMemory))
	pod.InitContainers, pod.Containers = []corev1.Container{seed}, []corev1.Container{witness}
	return job
}
