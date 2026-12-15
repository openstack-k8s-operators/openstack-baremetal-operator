package functional

import (
	"errors"
	"os"

	metal3v1 "github.com/metal3-io/baremetal-operator/apis/metal3.io/v1alpha1"
	. "github.com/onsi/ginkgo/v2" //revive:disable:dot-imports
	. "github.com/onsi/gomega"    //revive:disable:dot-imports
	v1 "k8s.io/api/core/v1"
	k8s_errors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"

	"github.com/openstack-k8s-operators/lib-common/modules/common/annotations"
	"github.com/openstack-k8s-operators/openstack-baremetal-operator/api/namespaces"
	baremetalv1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/api/v1beta1"
	webhookv1beta1 "github.com/openstack-k8s-operators/openstack-baremetal-operator/internal/webhook/v1beta1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

var _ = Describe("OpenStackBaremetalSet Webhook", func() {

	var baremetalSetName types.NamespacedName
	var bmhName types.NamespacedName
	var bmhName1 types.NamespacedName
	var bmhName2 types.NamespacedName

	BeforeEach(func() {
		baremetalSetName = types.NamespacedName{
			Name:      "edpm-compute-baremetalset",
			Namespace: namespace,
		}
		bmhName = types.NamespacedName{
			Name:      "compute-0",
			Namespace: namespace,
		}
		bmhName1 = types.NamespacedName{
			Name:      "compute-1",
			Namespace: namespace,
		}
		bmhName2 = types.NamespacedName{
			Name:      "compute-3",
			Namespace: namespace,
		}

	})
	When("When creating BaremetalSet", func() {
		BeforeEach(func() {
			DeferCleanup(th.DeleteInstance, CreateBaremetalHost(bmhName))
			bmh := GetBaremetalHost(bmhName)
			Eventually(func(g Gomega) {
				// OpenStackBaremetalSet has the same name as OpenStackDataPlaneNodeSet
				bmh.Status.Provisioning.State = metal3v1.StateAvailable
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())

			}, th.Timeout, th.Interval).Should(Succeed())

		})
		It("It should not fail if enough bmhs are available", func() {
			spec := DefaultBaremetalSetSpec(baremetalSetName, false)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})

		It("It should fail if not enough bmhs are available", func() {
			spec := TwoNodeBaremetalSetSpec(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).Should(HaveOccurred())
			var statusError *k8s_errors.StatusError
			Expect(errors.As(err, &statusError)).To(BeTrue())
			Expect(statusError.ErrStatus.Message).To(
				ContainSubstring(
					"unable to find 2 requested BaremetalHosts"),
			)
		})

		It("It should fail when suffiecient BMHs are not offine", func() {
			bmh := GetBaremetalHost(bmhName)
			Eventually(func(g Gomega) {
				// OpenStackBaremetalSet has the same name as OpenStackDataPlaneNodeSet
				bmh.Spec.Online = true
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())

			}, th.Timeout, th.Interval).Should(Succeed())
			spec := DefaultBaremetalSetSpec(baremetalSetName, false)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})
		It("It should fail when all BMHs have consumerRef", func() {
			bmh := GetBaremetalHost(bmhName)
			Eventually(func(g Gomega) {
				// OpenStackBaremetalSet has the same name as OpenStackDataPlaneNodeSet
				bmh.Spec.ConsumerRef = &v1.ObjectReference{}
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())

			}, th.Timeout, th.Interval).Should(Succeed())
			spec := DefaultBaremetalSetSpec(baremetalSetName, false)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})
	})

	When("When creating BaremetalSet with a node selector", func() {
		BeforeEach(func() {
			DeferCleanup(th.DeleteInstance, CreateBaremetalHostWithNodeLabel(
				bmhName, map[string]string{"nodeName": "compute-0"}))
			bmh := GetBaremetalHost(bmhName)
			DeferCleanup(th.DeleteInstance, CreateBaremetalHostWithNodeLabel(
				bmhName1, map[string]string{"nodeName": "compute-1"}))
			bmh1 := GetBaremetalHost(bmhName1)
			Eventually(func(g Gomega) {
				// OpenStackBaremetalSet has the same name as OpenStackDataPlaneNodeSet
				bmh.Status.Provisioning.State = metal3v1.StateAvailable
				bmh1.Status.Provisioning.State = metal3v1.StateAvailable
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh1)).To(Succeed())
			}, th.Timeout, th.Interval).Should(Succeed())

		})

		It("It should pass if node labels match", func() {
			spec := TwoNodeBaremetalSetSpecWithNodeLabel(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})

		It("It should fail if node labels don't match", func() {
			spec := TwoNodeBaremetalSetSpecWithWrongNodeLabel(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).Should(HaveOccurred())
			var statusError *k8s_errors.StatusError
			Expect(errors.As(err, &statusError)).To(BeTrue())
			Expect(statusError.ErrStatus.Message).To(
				ContainSubstring(
					"unable to find 2 requested BaremetalHosts"),
			)
		})
	})

	When("When creating BaremetalSet with skip webhook validation annotation", func() {
		BeforeEach(func() {
			DeferCleanup(th.DeleteInstance, CreateBaremetalHost(bmhName))
			bmh := GetBaremetalHost(bmhName)
			Eventually(func(g Gomega) {
				bmh.Status.Provisioning.State = metal3v1.StateAvailable
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())
			}, th.Timeout, th.Interval).Should(Succeed())
		})

		It("It should fail with insufficient BMHs even when the annotation is set", func() {
			spec := TwoNodeBaremetalSetSpec(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			metadata := object["metadata"].(map[string]any)
			metadata["annotations"] = map[string]any{
				annotations.SkipValidationAnnotation: "",
			}
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).Should(HaveOccurred())
			var statusError *k8s_errors.StatusError
			Expect(errors.As(err, &statusError)).To(BeTrue())
			Expect(statusError.ErrStatus.Message).To(
				ContainSubstring(
					"unable to find 2 requested BaremetalHosts"),
			)
		})

		It("should not skip validation nor warn when the annotation is set", func() {
			validator := &webhookv1beta1.OpenStackBaremetalSetCustomValidator{}
			obj := &baremetalv1.OpenStackBaremetalSet{
				ObjectMeta: metav1.ObjectMeta{
					Name:      baremetalSetName.Name,
					Namespace: baremetalSetName.Namespace,
					Annotations: map[string]string{
						annotations.SkipValidationAnnotation: "",
					},
				},
			}

			// The zero-value spec has bmhNamespace "" which is not in the
			// allowlist: validation runs and rejects the object instead of
			// being skipped by the annotation.
			warnings, err := validator.ValidateCreate(th.Ctx, obj)
			Expect(err).Should(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(namespaces.BmhEnvVar))
			Expect(warnings).To(BeEmpty())

			warnings, err = validator.ValidateUpdate(th.Ctx, obj, obj)
			Expect(err).Should(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring(namespaces.BmhEnvVar))
			Expect(warnings).To(BeEmpty())

			warnings, err = validator.ValidateDelete(th.Ctx, obj)
			Expect(err).ShouldNot(HaveOccurred())
			Expect(warnings).To(BeEmpty())
		})
	})

	When("When creating BaremetalSet with a bmhNamespace outside the allowlist", func() {
		BeforeEach(func() {
			DeferCleanup(th.DeleteInstance, CreateBaremetalHost(bmhName))
			bmh := GetBaremetalHost(bmhName)
			Eventually(func(g Gomega) {
				bmh.Status.Provisioning.State = metal3v1.StateAvailable
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())
			}, th.Timeout, th.Interval).Should(Succeed())
		})

		It("It should fail when the bmhNamespace is not allowlisted", func() {
			// CVE-2026-133354: restrict the allowlists so the custom
			// resource namespace is in neither of them. The env vars are
			// read on every validation, so no restart is needed.
			Expect(os.Setenv(namespaces.BmhEnvVar, secondaryNamespace)).To(Succeed())
			Expect(os.Unsetenv(namespaces.AllowedEnvVar)).To(Succeed())

			spec := DefaultBaremetalSetSpec(baremetalSetName, false)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).Should(HaveOccurred())
			var statusError *k8s_errors.StatusError
			Expect(errors.As(err, &statusError)).To(BeTrue())
			Expect(statusError.ErrStatus.Message).To(
				ContainSubstring("not in the " + namespaces.BmhEnvVar +
					" or " + namespaces.AllowedEnvVar + " allowlists"))
		})

		It("It should accept a bmhNamespace listed in the allowed custom resource namespaces", func() {
			// CVE-2026-133354: OPENSTACK_ALLOWED_NAMESPACES namespaces are
			// valid BMH namespaces too (install_yamls keeps BMHs in the
			// control-plane namespace), even when they are not listed in
			// OPENSTACK_BMH_NAMESPACES.
			Expect(os.Setenv(namespaces.AllowedEnvVar, baremetalSetName.Namespace)).To(Succeed())
			Expect(os.Setenv(namespaces.BmhEnvVar, secondaryNamespace)).To(Succeed())

			spec := DefaultBaremetalSetSpec(baremetalSetName, false)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
			DeferCleanup(th.DeleteInstance, unstructuredObj)
		})
	})

	When("When creating BaremetalSet with node selectors", func() {
		BeforeEach(func() {
			DeferCleanup(th.DeleteInstance, CreateBaremetalHostWithNodeLabel(
				bmhName, map[string]string{"nodeType": "compute", "dummyLabel": "dummy", "nodeName": "compute-1"}))
			bmh := GetBaremetalHost(bmhName)
			DeferCleanup(th.DeleteInstance, CreateBaremetalHostWithNodeLabel(
				bmhName1, map[string]string{"nodeType": "compute", "nodeName": "compute-0", "dummyLabel": "dummy"}))
			bmh1 := GetBaremetalHost(bmhName1)
			DeferCleanup(th.DeleteInstance, CreateBaremetalHostWithNodeLabel(
				bmhName2, map[string]string{"nodeType": "compute", "dummyLabel": "dummy"}))
			bmh2 := GetBaremetalHost(bmhName2)

			Eventually(func(g Gomega) {
				// OpenStackBaremetalSet has the same name as OpenStackDataPlaneNodeSet
				bmh.Status.Provisioning.State = metal3v1.StateAvailable
				bmh1.Status.Provisioning.State = metal3v1.StateAvailable
				bmh2.Status.Provisioning.State = metal3v1.StateAvailable
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh)).To(Succeed())
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh1)).To(Succeed())
				g.Expect(th.K8sClient.Status().Update(th.Ctx, bmh2)).To(Succeed())
			}, th.Timeout, th.Interval).Should(Succeed())

		})

		It("It should pass if node labels are same", func() {
			spec := MultiNodeBaremetalSetSpecWithSameNodeLabel(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})

		It("It should pass if overlapping node labels match", func() {
			spec := MultiNodeBaremetalSetSpecWithOverlappingNodeLabels(baremetalSetName.Namespace)
			object := DefaultBaremetalSetTemplate(baremetalSetName, spec)
			unstructuredObj := &unstructured.Unstructured{Object: object}
			_, err := controllerutil.CreateOrPatch(
				th.Ctx, th.K8sClient, unstructuredObj, func() error { return nil })
			Expect(err).ShouldNot(HaveOccurred())
		})

	})

})
