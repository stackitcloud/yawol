package helper

import (
	"encoding/base64"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"gopkg.in/yaml.v3"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"

	yawolv1beta1 "github.com/stackitcloud/yawol/api/v1beta1"
)

var _ = Describe("loadbalancermachine", Serial, Ordered, func() {
	Describe("promtail config", func() {
		When("external labels are set", func() {
			It("should render them in the promtail config", func() {
				logForward := yawolv1beta1.LoadBalancerLogForward{
					LokiURL: "localhost",
					Labels: map[string]string{
						"foo": "bar",
						"env": "testing",
					},
				}

				config, err := generatePromtailConfig("some-lb", "some-lbm", logForward)
				Expect(err).ToNot(HaveOccurred())

				expected := `server:
  disable: true

positions:
  filename: /tmp/positions.yaml

clients:
  - url: 'localhost'
    proxy_url: ''

scrape_configs:
  - job_name: messages
    static_configs:
      - targets:
          - localhost
        labels:
          __path__: /var/log/messages
          application: messages
          env: testing
          foo: bar
          job: yawol-logs
          lb: some-lb
          lbm: some-lbm
          `
				Expect(config).To(Equal(expected))
			})
		})
		When("proxy url is set", func() {
			It("should render it in the promtail config", func() {
				logForward := yawolv1beta1.LoadBalancerLogForward{
					LokiURL:  "localhost",
					ProxyURL: "proxy-url",
				}

				config, err := generatePromtailConfig("some-lb", "some-lbm", logForward)
				Expect(err).ToNot(HaveOccurred())

				expected := `server:
  disable: true

positions:
  filename: /tmp/positions.yaml

clients:
  - url: 'localhost'
    proxy_url: 'proxy-url'

scrape_configs:
  - job_name: messages
    static_configs:
      - targets:
          - localhost
        labels:
          __path__: /var/log/messages
          application: messages
          job: yawol-logs
          lb: some-lb
          lbm: some-lbm
          `
				Expect(config).To(Equal(expected))
			})
		})
	})

	Describe("GenerateUserData", func() {
		It("should not render loopback VIP script by default", func() {
			lb := &yawolv1beta1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-lb",
					Namespace: "default",
				},
			}
			lbm := &yawolv1beta1.LoadBalancerMachine{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-lbm",
					Namespace: "default",
				},
			}

			userData, err := GenerateUserData("kubeconfig-data", lb, lbm, "10.0.0.42", 30, nil, nil)
			Expect(err).ToNot(HaveOccurred())

			var cloudConfig struct {
				WriteFiles []struct {
					Path string `yaml:"path"`
				} `yaml:"write_files"`
				RunCmd [][]string `yaml:"runcmd"`
			}
			Expect(yaml.Unmarshal([]byte(userData), &cloudConfig)).To(Succeed())

			for _, f := range cloudConfig.WriteFiles {
				Expect(f.Path).ToNot(Equal("/etc/local.d/yawol-vip.start"))
			}
			for _, cmd := range cloudConfig.RunCmd {
				Expect(strings.Join(cmd, " ")).ToNot(Equal("/etc/local.d/yawol-vip.start"))
			}
		})

		It("should render loopback VIP and ARP sysctl script before starting keepalived when acceptBackupTraffic is enabled", func() {
			lb := &yawolv1beta1.LoadBalancer{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-lb",
					Namespace: "default",
					Annotations: map[string]string{
						yawolv1beta1.LoadBalancerAcceptBackupTraffic: "true",
					},
				},
			}
			lbm := &yawolv1beta1.LoadBalancerMachine{
				ObjectMeta: metav1.ObjectMeta{
					Name:      "test-lbm",
					Namespace: "default",
				},
			}

			userData, err := GenerateUserData("kubeconfig-data", lb, lbm, "10.0.0.42", 30, nil, nil)
			Expect(err).ToNot(HaveOccurred())

			var cloudConfig struct {
				WriteFiles []struct {
					Encoding    string `yaml:"encoding"`
					Content     string `yaml:"content"`
					Owner       string `yaml:"owner"`
					Path        string `yaml:"path"`
					Permissions string `yaml:"permissions"`
				} `yaml:"write_files"`
				RunCmd [][]string `yaml:"runcmd"`
			}
			Expect(yaml.Unmarshal([]byte(userData), &cloudConfig)).To(Succeed())

			filesByPath := map[string]string{}
			for _, f := range cloudConfig.WriteFiles {
				if f.Encoding == "b64" {
					decoded, decodeErr := base64.StdEncoding.DecodeString(f.Content)
					Expect(decodeErr).ToNot(HaveOccurred())
					filesByPath[f.Path] = string(decoded)
				} else {
					filesByPath[f.Path] = f.Content
				}
			}

			Expect(filesByPath).To(HaveKey("/etc/local.d/yawol-vip.start"))
			vipScript := filesByPath["/etc/local.d/yawol-vip.start"]
			Expect(vipScript).To(ContainSubstring("/sbin/sysctl -w net.ipv4.conf.all.arp_ignore=1 net.ipv4.conf.all.arp_announce=2"))
			Expect(vipScript).To(ContainSubstring("/sbin/ip addr add 10.0.0.42/32 dev lo scope host"))
			Expect(strings.Index(vipScript, "sysctl")).To(BeNumerically("<", strings.Index(vipScript, "ip addr add")))

			var vipCmdIdx, localEnableIdx, keepalivedIdx = -1, -1, -1
			for i, cmd := range cloudConfig.RunCmd {
				joined := strings.Join(cmd, " ")
				switch joined {
				case "/etc/local.d/yawol-vip.start":
					vipCmdIdx = i
				case "/sbin/rc-update add local default":
					localEnableIdx = i
				case "/sbin/rc-service keepalived restart":
					keepalivedIdx = i
				}
			}
			Expect(vipCmdIdx).To(BeNumerically(">=", 0))
			Expect(localEnableIdx).To(BeNumerically(">=", 0))
			Expect(keepalivedIdx).To(BeNumerically(">", vipCmdIdx))
		})
	})
})

type relCondTest struct {
	conditions      *[]corev1.NodeCondition
	expiration      metav1.Time
	checkTransition bool
	expect          bool
	expectReason    string
}

var _ = DescribeTable("areRelevantConditionsMet",
	func(t relCondTest) {
		machine := &yawolv1beta1.LoadBalancerMachine{
			Status: yawolv1beta1.LoadBalancerMachineStatus{
				Conditions: t.conditions,
			},
		}
		res, reason := AreRelevantConditionsMet(machine, t.expiration, t.checkTransition)
		if t.expectReason != "" {
			Expect(reason).To(ContainSubstring(t.expectReason))
		}
		Expect(res).To(Equal(t.expect))
	},
	Entry("No Conditions", relCondTest{
		conditions: nil,
		expect:     false,
	}),
	Entry("empty Conditions", relCondTest{
		conditions: &[]corev1.NodeCondition{},
		expect:     false,
	}),
	Entry("all conditions met", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{Type: corev1.NodeConditionType(ConfigReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		checkTransition: false,
		expect:          true,
	}),
	Entry("a required condition is missing", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		expect:       false,
		expectReason: "required condition ConfigReady not present on machine",
	}),
	Entry("a unrelated condition is fale", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{Type: corev1.NodeConditionType(ConfigReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
			{Type: "foo", Status: corev1.ConditionFalse},
		},
		expect: true,
	}),
	Entry("a required condition is false", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{Type: corev1.NodeConditionType(ConfigReady), Status: corev1.ConditionFalse},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		expect:       false,
		expectReason: "condition ConfigReady is in status False",
	}),
	Entry("a required condition is too old", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{
				Type:              corev1.NodeConditionType(ConfigReady),
				Status:            corev1.ConditionTrue,
				LastHeartbeatTime: metav1.Time{Time: time.Time{}.Add(-5 * time.Minute)},
			},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		checkTransition: false,
		expect:          false,
		expectReason:    "condition ConfigReady heartbeat is stale",
	}),
	Entry("with transition check: a condition is failed, but just happened", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{
				Type:               corev1.NodeConditionType(ConfigReady),
				Status:             corev1.ConditionFalse,
				LastTransitionTime: metav1.Time{},
			},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		checkTransition: true,
		expect:          true,
	}),
	Entry("with transition check: a condition is failed, some time ago", relCondTest{
		conditions: &[]corev1.NodeCondition{
			{
				Type:               corev1.NodeConditionType(ConfigReady),
				Status:             corev1.ConditionFalse,
				LastTransitionTime: metav1.Time{Time: time.Time{}.Add(-5 * time.Minute)},
			},
			{Type: corev1.NodeConditionType(EnvoyReady), Status: corev1.ConditionTrue},
			{Type: corev1.NodeConditionType(EnvoyUpToDate), Status: corev1.ConditionTrue},
		},
		checkTransition: true,
		expect:          false,
	}),
)

var _ = Describe("generateChronyConfig", func() {
	var (
		pools, servers []string
	)

	BeforeEach(func() {
		pools = []string{"pool.a.org", "pool.b.org"}
		servers = []string{"ntp.a.org", "10.0.10.1"}
	})

	It("should use pool.ntp.org if neither pools nor servers are specified", func() {
		Expect(generateChronyConfig(nil, nil)).To(BeEquivalentTo(`pool pool.ntp.org iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))
	})

	It("should use the configured pools", func() {
		Expect(generateChronyConfig(pools[:1], nil)).To(BeEquivalentTo(`pool pool.a.org iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))

		Expect(generateChronyConfig(pools, nil)).To(BeEquivalentTo(`pool pool.a.org iburst
pool pool.b.org iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))
	})

	It("should use the configured servers", func() {
		Expect(generateChronyConfig(nil, servers[:1])).To(BeEquivalentTo(`server ntp.a.org iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))

		Expect(generateChronyConfig(nil, servers)).To(BeEquivalentTo(`server ntp.a.org iburst
server 10.0.10.1 iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))
	})

	It("should use both the configured pools and servers", func() {
		Expect(generateChronyConfig(pools, servers)).To(BeEquivalentTo(`pool pool.a.org iburst
pool pool.b.org iburst
server ntp.a.org iburst
server 10.0.10.1 iburst
# Settings from alpine default chrony config
driftfile /var/lib/chrony/chrony.drift
rtcsync
# prevent chrony from opening ports on the LoadBalancer machine
cmdport 0

# Settings from cloud-init generated chrony config
# Stop bad estimates upsetting machine clock.
maxupdateskew 100.0
# Step the system clock instead of slewing it if the adjustment is larger than
# one second, but only in the first three clock updates.
makestep 1 3
`))
	})
})

var _ = DescribeTable("GetHashForLoadBalancerMachineSet",
	func(lb *yawolv1beta1.LoadBalancer, expectedHash string) {
		hash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())
		Expect(hash).To(Equal(expectedHash))
	},
	Entry("empty config", &yawolv1beta1.LoadBalancer{}, "ogwzb3hasmo2o2tj"),
	Entry("basic config", &yawolv1beta1.LoadBalancer{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "testspace",
		},
		Spec: yawolv1beta1.LoadBalancerSpec{
			DebugSettings: yawolv1beta1.LoadBalancerDebugSettings{
				Enabled:    true,
				SshkeyName: "key",
			},
			Options: yawolv1beta1.LoadBalancerOptions{
				LogForward: yawolv1beta1.LoadBalancerLogForward{
					Enabled: true,
					LokiURL: "url",
				},
				ServerGroupPolicy: "affinity",
			},
		},
		Status: yawolv1beta1.LoadBalancerStatus{
			PortID:          ptr.To("port"),
			ServerGroupName: ptr.To("group-name"),
		},
	}, "5h3dhrkdncr5csa7"),
	Entry("basic config with extra fields but same hash", &yawolv1beta1.LoadBalancer{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test",
			Namespace: "testspace",
			Annotations: map[string]string{
				yawolv1beta1.LoadBalancerRestartedAt: "",
			},
		},
		Spec: yawolv1beta1.LoadBalancerSpec{
			DebugSettings: yawolv1beta1.LoadBalancerDebugSettings{
				Enabled:    true,
				SshkeyName: "key",
			},
			Options: yawolv1beta1.LoadBalancerOptions{
				LogForward: yawolv1beta1.LoadBalancerLogForward{
					Enabled: true,
					LokiURL: "url",
				},
				ServerGroupPolicy: "affinity",
				InternalLB:        true, // extra
			},
			Replicas: 3, // extra
		},
		Status: yawolv1beta1.LoadBalancerStatus{
			PortID:          ptr.To("port"),
			ServerGroupName: ptr.To("group-name"),
			ExternalIP:      ptr.To("1.2.3.4"), // extra
		},
	}, "5h3dhrkdncr5csa7"),
)

var _ = Describe("GetHashForLoadBalancerMachineSet restartedAt annotation", func() {
	It("should change hash when restartedAt annotation is set or updated", func() {
		lb := &yawolv1beta1.LoadBalancer{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "testspace",
			},
		}

		baseHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())

		lb.Annotations = map[string]string{
			yawolv1beta1.LoadBalancerRestartedAt: "2026-12-29T12:00:00Z",
		}
		firstRestartHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())
		Expect(firstRestartHash).ToNot(Equal(baseHash))

		lb.Annotations[yawolv1beta1.LoadBalancerRestartedAt] = "2026-12-29T12:05:00Z"
		secondRestartHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())
		Expect(secondRestartHash).ToNot(Equal(baseHash))
		Expect(secondRestartHash).ToNot(Equal(firstRestartHash))
	})
})

var _ = Describe("GetHashForLoadBalancerMachineSet acceptBackupTraffic annotation", func() {
	It("should keep hash unchanged when disabled and change hash when enabled", func() {
		lb := &yawolv1beta1.LoadBalancer{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test",
				Namespace: "testspace",
			},
		}

		baseHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())

		lb.Annotations = map[string]string{
			yawolv1beta1.LoadBalancerAcceptBackupTraffic: "false",
		}
		disabledHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())
		Expect(disabledHash).To(Equal(baseHash))

		lb.Annotations[yawolv1beta1.LoadBalancerAcceptBackupTraffic] = "true"
		enabledHash, err := GetHashForLoadBalancerMachineSet(lb)
		Expect(err).ToNot(HaveOccurred())
		Expect(enabledHash).ToNot(Equal(baseHash))
	})
})
