package metrics

import "testing"

func TestClassifyVirtualization(t *testing.T) {
	cases := []struct {
		name     string
		sig      VirtSignals
		wantType string
		wantRole string
		wantProd string
	}{
		{
			name: "baremetal_ovh_with_docker_host_role",
			sig: VirtSignals{
				GOOS:              "linux",
				SystemdDetectVirt: "none",
				SysVendor:         "Supermicro",
				ProductName:       "SYS-510T-M",
				GopsVirtSystem:    "docker",
				GopsVirtRole:      "host",
			},
			wantType: "dedicated",
			wantRole: "baremetal",
			wantProd: "Supermicro SYS-510T-M",
		},
		{
			name: "kvm_qemu_netcup",
			sig: VirtSignals{
				GOOS:              "linux",
				SystemdDetectVirt: "kvm",
				SysVendor:         "QEMU",
				ProductName:       "Standard PC (i440FX + PIIX, 1996)",
			},
			wantType: "kvm",
			wantRole: "vm",
			wantProd: "QEMU Standard PC (i440FX + PIIX, 1996)",
		},
		{
			name: "hetzner_cloud_dmi_only",
			sig: VirtSignals{
				GOOS:        "linux",
				SysVendor:   "Hetzner",
				ProductName: "vServer",
				CPUInfo:     "flags : fpu vme hypervisor",
			},
			wantType: "vm",
			wantRole: "vm",
			wantProd: "Hetzner vServer",
		},
		{
			name: "digitalocean_kvm",
			sig: VirtSignals{
				GOOS:        "linux",
				SysVendor:   "DigitalOcean",
				ProductName: "Droplet",
			},
			wantType: "kvm",
			wantRole: "vm",
			wantProd: "DigitalOcean Droplet",
		},
		{
			name: "vmware",
			sig: VirtSignals{
				GOOS:        "linux",
				SysVendor:   "VMware, Inc.",
				ProductName: "VMware Virtual Platform",
			},
			wantType: "vmware",
			wantRole: "vm",
			wantProd: "VMware, Inc. VMware Virtual Platform",
		},
		{
			name: "hyperv",
			sig: VirtSignals{
				GOOS:        "linux",
				SysVendor:   "Microsoft Corporation",
				ProductName: "Virtual Machine",
			},
			wantType: "hyperv",
			wantRole: "vm",
			wantProd: "Microsoft Corporation Virtual Machine",
		},
		{
			name: "xen",
			sig: VirtSignals{
				GOOS:           "linux",
				HypervisorType: "xen",
			},
			wantType: "xen",
			wantRole: "vm",
		},
		{
			name: "lxc_container",
			sig: VirtSignals{
				GOOS:              "linux",
				SystemdDetectVirt: "lxc",
			},
			wantType: "lxc",
			wantRole: "container",
		},
		{
			name: "openvz_container",
			sig: VirtSignals{
				GOOS:      "linux",
				HasProcVZ: true,
				HasProcBC: false,
			},
			wantType: "openvz",
			wantRole: "container",
		},
		{
			name: "docker_container",
			sig: VirtSignals{
				GOOS:         "linux",
				HasDockerEnv: true,
			},
			wantType: "docker",
			wantRole: "container",
		},
		{
			name: "oem_placeholder_filtered",
			sig: VirtSignals{
				GOOS:              "linux",
				SystemdDetectVirt: "none",
				SysVendor:         "To Be Filled By O.E.M.",
				ProductName:       "Default string",
			},
			wantType: "dedicated",
			wantRole: "baremetal",
			wantProd: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyVirtualization(tc.sig)
			if got.VirtType != tc.wantType || got.VirtRole != tc.wantRole || got.VirtProduct != tc.wantProd {
				t.Fatalf("got %+v, want type=%q role=%q prod=%q", got, tc.wantType, tc.wantRole, tc.wantProd)
			}
		})
	}
}
