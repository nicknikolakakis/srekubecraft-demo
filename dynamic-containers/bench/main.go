package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

const ns = "agents"

func main() {
	kctx := flag.String("context", "kind-dynamic-demo", "kubeconfig context")
	image := flag.String("image", "", "tool image, pinned by digest")
	n := flag.Int("n", 20, "tool calls per mode")
	flag.Parse()
	if err := run(*kctx, *image, *n); err != nil {
		slog.Error("bench failed", "err", err)
		os.Exit(1)
	}
}

func run(kctx, image string, n int) error {
	cfg, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		clientcmd.NewDefaultClientConfigLoadingRules(),
		&clientcmd.ConfigOverrides{CurrentContext: kctx}).ClientConfig()
	if err != nil {
		return err
	}
	cs, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	id := fmt.Sprintf("b%d", time.Now().Unix())
	var started, finished = map[string][]time.Duration{}, map[string][]time.Duration{}
	// interleave the modes so node noise hits both
	for i := range n {
		name := fmt.Sprintf("%s-%d", id, i)
		for _, mode := range []string{"new-pod", "dynamic"} {
			r, f, err := call(ctx, cs, mode, name, image)
			if err != nil {
				return fmt.Errorf("%s %s: %w", mode, name, err)
			}
			started[mode] = append(started[mode], r)
			finished[mode] = append(finished[mode], f)
		}
	}
	fmt.Printf("%-10s %-22s %8s %8s %8s\n", "mode", "until", "p50", "p95", "max")
	for _, mode := range []string{"new-pod", "dynamic"} {
		report(mode, "started (observed)", started[mode])
		report(mode, "finished (observed)", finished[mode])
	}
	return nil
}

func call(ctx context.Context, cs kubernetes.Interface, mode, name, image string) (time.Duration, time.Duration, error) {
	pods, pod := cs.CoreV1().Pods(ns), "agent"
	if mode == "new-pod" {
		pod = name
	}
	w, err := pods.Watch(ctx, metav1.ListOptions{FieldSelector: "metadata.name=" + pod})
	if err != nil {
		return 0, 0, err
	}
	defer w.Stop()

	c := container(name, image)
	t0 := time.Now()
	if mode == "new-pod" {
		_, err = pods.Create(ctx, newPod(name, c), metav1.CreateOptions{})
	} else {
		err = patch(ctx, cs, c)
	}
	if err != nil {
		return 0, 0, err
	}
	var started time.Duration
	for ev := range w.ResultChan() {
		p, ok := ev.Object.(*corev1.Pod)
		if !ok {
			return 0, 0, fmt.Errorf("unexpected watch event %s", ev.Type)
		}
		for _, s := range p.Status.ContainerStatuses {
			if s.Name != name {
				continue
			}
			if started == 0 && (s.State.Running != nil || s.State.Terminated != nil) {
				started = time.Since(t0)
			}
			if t := s.State.Terminated; t != nil {
				if t.ExitCode != 0 {
					return 0, 0, fmt.Errorf("exit code %d: %s", t.ExitCode, t.Message)
				}
				finished := time.Since(t0)
				if mode == "dynamic" {
					err = patch(ctx, cs, map[string]string{"$patch": "delete", "name": name})
				}
				return started, finished, err
			}
		}
	}
	return 0, 0, fmt.Errorf("watch closed: %w", context.Cause(ctx))
}

func patch(ctx context.Context, cs kubernetes.Interface, c any) error {
	b, err := json.Marshal(map[string]any{"spec": map[string]any{"containers": []any{c}}})
	if err != nil {
		return err
	}
	_, err = cs.CoreV1().Pods(ns).Patch(ctx, "agent", types.StrategicMergePatchType, b, metav1.PatchOptions{}, "dynamic")
	return err
}

func container(name, image string) corev1.Container {
	no := false
	rl := corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("50m"), corev1.ResourceMemory: resource.MustParse("32Mi")}
	return corev1.Container{
		Name: name, Image: image, Command: []string{"true"},
		Resources: corev1.ResourceRequirements{Requests: rl, Limits: rl},
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: &no,
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
	}
}

func newPod(name string, c corev1.Container) *corev1.Pod {
	yes, uid := true, int64(10001)
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: map[string]string{"app.kubernetes.io/name": "bench"}},
		Spec: corev1.PodSpec{
			RestartPolicy: corev1.RestartPolicyNever,
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: &yes, RunAsUser: &uid,
				SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
			},
			Containers: []corev1.Container{c},
		},
	}
}

func report(mode, until string, d []time.Duration) {
	slices.Sort(d)
	q := func(p int) time.Duration { return d[(len(d)-1)*p/100].Round(time.Millisecond) }
	fmt.Printf("%-10s %-22s %8s %8s %8s\n", mode, until, q(50), q(95), q(100))
}
