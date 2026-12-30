package e2e

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	topolvmv1 "github.com/topolvm/topolvm/api/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func testNodeAdmissionPolicy() {
	ctx := context.Background()
	var nodeClient client.Client
	var ownNodeName string

	BeforeEach(func() {
		var pods corev1.PodList
		err := getObjects(&pods, "pod", "-n", "topolvm-system", "-l", "app.kubernetes.io/component=node",
			"--field-selector", "status.phase=Running")
		Expect(err).ShouldNot(HaveOccurred())
		pod := pods.Items[0]
		ownNodeName = pod.Spec.NodeName

		token, err := kubectl("create", "token", "-n", "topolvm-system", pod.Spec.ServiceAccountName,
			"--bound-object-kind", "Pod", "--bound-object-name", pod.Name)
		Expect(err).ShouldNot(HaveOccurred())
		config := rest.AnonymousClientConfig(loadKubeConfig())
		config.BearerToken = strings.TrimSpace(string(token))
		nodeClient = newK8sClient(config)
	})

	patchNode := func(name string, mutate func(*corev1.Node)) error {
		var node corev1.Node
		Expect(getObjects(&node, "node", name)).Should(Succeed())
		patch := client.MergeFrom(node.DeepCopy())
		mutate(&node)
		return nodeClient.Patch(ctx, &node, patch, client.DryRunAll)
	}
	annotate := func(node *corev1.Node) {
		metav1.SetMetaDataAnnotation(&node.ObjectMeta, "e2e-test", "node-admission-policy")
	}
	createLogicalVolume := func(nodeName string) error {
		return nodeClient.Create(ctx, &topolvmv1.LogicalVolume{
			ObjectMeta: metav1.ObjectMeta{Name: "node-admission-policy"},
			Spec: topolvmv1.LogicalVolumeSpec{
				Name:     "node-admission-policy",
				NodeName: nodeName,
				Size:     resource.MustParse("1Gi"),
			},
		}, client.DryRunAll)
	}

	It("should allow topolvm-node to change its own Node and LogicalVolumes", func() {
		Expect(patchNode(ownNodeName, annotate)).Should(Succeed())
		Expect(createLogicalVolume(ownNodeName)).Should(Succeed())
	})

	It("should deny topolvm-node changing the spec or the owner references of its own Node", func() {
		err := patchNode(ownNodeName, func(node *corev1.Node) {
			node.Spec.Unschedulable = !node.Spec.Unschedulable
		})
		Expect(err).Should(MatchError(ContainSubstring("may not change the spec of a Node")))

		err = patchNode(ownNodeName, func(node *corev1.Node) {
			node.OwnerReferences = append(node.OwnerReferences, metav1.OwnerReference{
				APIVersion: "v1", Kind: "Node", Name: "owner", UID: "00000000-0000-0000-0000-000000000000",
			})
		})
		Expect(err).Should(MatchError(ContainSubstring("may not change the owner references of a Node")))
	})

	It("should deny topolvm-node changing the LogicalVolumes of another Node", func() {
		err := createLogicalVolume("another-node")
		Expect(err).Should(MatchError(ContainSubstring("may change only the LogicalVolumes of the Node its pod runs on")))
	})

	It("should deny topolvm-node changing another Node", func() {
		skipIfSingleNode()
		err := patchNode(controlPlaneNodeName, annotate)
		Expect(err).Should(MatchError(ContainSubstring("may change only the Node its pod runs on")))
	})
}
