/*
Copyright 2022.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package functional

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-logr/logr"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	metal3v1 "github.com/metal3-io/baremetal-operator/apis/metal3.io/v1alpha1"
	"github.com/openstack-k8s-operators/openstack-baremetal-operator/api/namespaces"
	baremetalv1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/api/v1beta1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	//revive:disable-next-line:dot-imports
	. "github.com/openstack-k8s-operators/lib-common/modules/common/test/helpers"
	controllers "github.com/openstack-k8s-operators/openstack-baremetal-operator/internal/controller"
	webhookv1beta1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/internal/webhook/v1beta1"
	//+kubebuilder:scaffold:imports
)

// These tests use Ginkgo (BDD-style Go testing framework). Refer to
// http://onsi.github.io/ginkgo/ to learn more about Ginkgo.

var (
	k8sClient          client.Client // You'll be using this client in your tests.
	testEnv            *envtest.Environment
	ctx                context.Context
	cancel             context.CancelFunc
	logger             logr.Logger
	th                 *TestHelper
	namespace          string
	secondaryNamespace string

	baremetalSetReconciler *controllers.OpenStackBaremetalSetReconciler
)

const (
	timeout = 45 * time.Second
	// have maximum 100 retries before the timeout hits
	interval = timeout / 100
)

func TestAPIs(t *testing.T) {
	RegisterFailHandler(Fail)

	RunSpecs(t, "Controller Suite")
}

var _ = BeforeSuite(func() {
	logf.SetLogger(zap.New(zap.WriteTo(GinkgoWriter), zap.UseDevMode(true)))

	// Set OPERATOR_TEMPLATES to point to the templates directory
	err := os.Setenv("OPERATOR_TEMPLATES", filepath.Join("..", "..", "templates"))
	Expect(err).NotTo(HaveOccurred())

	ctx, cancel = context.WithCancel(context.TODO())

	By("bootstrapping test environment")
	testEnv = &envtest.Environment{
		CRDDirectoryPaths: []string{
			filepath.Join("..", "..", "config", "crd", "bases"),
			filepath.Join("metal3-crds"),
		},
		// Increase this to 60 or 120 seconds for the single-core run
		ControlPlaneStartTimeout: 120 * time.Second,
		// Give it plenty of time to wind down (e.g., 60-120 seconds)
		ControlPlaneStopTimeout: 120 * time.Second,
		WebhookInstallOptions: envtest.WebhookInstallOptions{
			Paths: []string{filepath.Join("..", "..", "config", "webhook")},
			// NOTE(gibi): if localhost is resolved to ::1 (ipv6) then starting
			// the webhook fails as it try to parse the address as ipv4 and
			// failing on the colons in ::1
			LocalServingHost: "127.0.0.1",
		},
		ErrorIfCRDPathMissing: true,
		ControlPlane: envtest.ControlPlane{
			APIServer: &envtest.APIServer{
				Args: []string{
					"--service-cluster-ip-range=10.0.0.0/12", // 65k+ IPs
					"--disable-admission-plugins=ResourceQuota,ServiceAccount,NamespaceLifecycle",
				},
			},
		},
	}

	// cfg is defined in this file globally.
	cfg, err := testEnv.Start()
	Expect(err).NotTo(HaveOccurred())
	Expect(cfg).NotTo(BeNil())

	// NOTE(gibi): Need to add all API schemas our operator can own.
	// Keep this in synch with PlacementAPIReconciler.SetupWithManager,
	// otherwise the reconciler loop will silently not start
	// in the test env.
	err = baremetalv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = metal3v1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = corev1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	err = appsv1.AddToScheme(scheme.Scheme)
	Expect(err).NotTo(HaveOccurred())
	//+kubebuilder:scaffold:scheme

	logger = ctrl.Log.WithName("---Test---")

	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme.Scheme})
	Expect(err).NotTo(HaveOccurred())
	Expect(k8sClient).NotTo(BeNil())
	th = NewTestHelper(ctx, k8sClient, timeout, interval, logger)
	Expect(th).NotTo(BeNil())

	// Start the controller-manager if goroutine
	webhookInstallOptions := &testEnv.WebhookInstallOptions
	k8sManager, err := ctrl.NewManager(cfg, ctrl.Options{
		Scheme: scheme.Scheme,
		Metrics: metricsserver.Options{
			BindAddress: "0",
		},
		WebhookServer: webhook.NewServer(
			webhook.Options{
				Host:    webhookInstallOptions.LocalServingHost,
				Port:    webhookInstallOptions.LocalServingPort,
				CertDir: webhookInstallOptions.LocalServingCertDir,
			}),
		LeaderElection: false,
	})
	Expect(err).ToNot(HaveOccurred())

	// Initialize webhook defaults
	baremetalv1.SetupDefaults()

	err = webhookv1beta1.SetupOpenStackBaremetalSetWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())

	err = webhookv1beta1.SetupOpenStackProvisionServerWebhookWithManager(k8sManager)
	Expect(err).NotTo(HaveOccurred())

	kclient, err := kubernetes.NewForConfig(cfg)
	Expect(err).ToNot(HaveOccurred(), "failed to create kclient")
	baremetalSetReconciler = &controllers.OpenStackBaremetalSetReconciler{
		Client:  k8sManager.GetClient(),
		Scheme:  k8sManager.GetScheme(),
		Kclient: kclient,
		Log:     ctrl.Log.WithName("controller").WithName("OpenStackBaremetalSet"),
	}
	err = baremetalSetReconciler.SetupWithManager(k8sManager)
	Expect(err).ToNot(HaveOccurred())

	err = (&controllers.OpenStackProvisionServerReconciler{
		Client:  k8sManager.GetClient(),
		Scheme:  k8sManager.GetScheme(),
		Kclient: kclient,
	}).SetupWithManager(k8sManager)
	Expect(err).ToNot(HaveOccurred())

	go func() {
		defer GinkgoRecover()
		err = k8sManager.Start(ctx)
		Expect(err).ToNot(HaveOccurred(), "failed to run manager")
	}()
})

var _ = BeforeEach(func() {
	// NOTE(gibi): We need to create a unique namespace for each test run
	// as namespaces cannot be deleted in a locally running envtest. See
	// https://book.kubebuilder.io/reference/envtest.html#namespace-usage-limitation
	namespace = uuid.New().String()
	th.CreateNamespace(namespace)

	secondaryNamespace = uuid.New().String()
	th.CreateNamespace(secondaryNamespace)

	// CVE-2026-133354: the webhook and the controller only accept
	// spec.bmhNamespace values listed in OPENSTACK_BMH_NAMESPACES. Point it
	// at the per-test namespaces (the env var is read on every validation
	// and reconcile, so per-test namespaces are picked up without a restart).
	Expect(os.Setenv(
		namespaces.BmhEnvVar,
		strings.Join([]string{namespace, secondaryNamespace}, ","),
	)).To(Succeed())

	// We still request the delete of the Namespace to properly cleanup if
	// we run the test in an existing cluster.
	DeferCleanup(th.DeleteNamespace, namespace)

	// Explicitly delete all OpenStackProvisionServer resources after each
	// spec. envtest does not run the Kubernetes garbage collector, so
	// ProvisionServers created as owned children of BaremetalSets are not
	// cascade-deleted when the parent is removed. Without this cleanup,
	// ports in the 6190-6210 range accumulate across specs until exhausted.
	DeferCleanup(func() {
		provServerList := &baremetalv1.OpenStackProvisionServerList{}
		if err := k8sClient.List(ctx, provServerList); err == nil {
			for i := range provServerList.Items {
				k8sClient.Delete(ctx, &provServerList.Items[i]) //nolint:errcheck,gosec
			}
		}
	})
})

var _ = AfterSuite(func() {
	By("tearing down the test environment")
	cancel()
	err := testEnv.Stop()
	Expect(err).NotTo(HaveOccurred())
})
