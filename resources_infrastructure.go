package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
)

func resourceAccount() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().forceNew().desc("Account name."),
		field(kindString, "state").computed().desc("Account state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE account. Accounts are create-only through the current API.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/accounts"),
		createWrapper: "account",
		readPath:      pathTemplate("/api/v1/accounts"),
		readWrapper:   "accounts",
		deleteNoop:    true,
	})
}

func resourceProject() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "account_id").required().forceNew().skipCreate().desc("Account that owns the project."),
		field(kindString, "name").required().desc("Project name."),
		field(kindMapInt, "quotas").optional().forceNew().validateWith(validateQuotaMap).desc("Optional hard limits keyed by instances, vcpus, memory_bytes, storage_bytes, or public_ipv4."),
		field(kindString, "state").computed().desc("Project state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE project.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/accounts/{account_id}/projects"),
		createWrapper: "project",
		readPath:      pathTemplate("/api/v1/projects"),
		readWrapper:   "projects",
		updatePath:    pathTemplate("/api/v1/projects/{id}"),
		updateMethod:  "PATCH",
		updateWrapper: "project",
		updateFields:  []string{"name"},
		deletePath:    pathTemplate("/api/v1/projects/{id}"),
		importFields:  []string{"account_id"},
	})
}

func resourceZone() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "name").required().desc("Zone name."),
		field(kindString, "description").optional().desc("Zone description."),
		field(kindString, "state").computed().desc("Zone state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Manages a LatticeVE zone.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/zones"),
		createWrapper: "zone",
		readPath:      pathTemplate("/api/v1/zones"),
		readWrapper:   "zones",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			payload := map[string]any{
				"name":        d.Get("name").(string),
				"description": d.Get("description").(string),
			}
			data, err := client.Send(ctx, "PATCH", resolvePath("/api/v1/zones/{id}", d), payload)
			if err != nil {
				return err
			}
			obj, err := unwrapObject(data, "zone")
			if err != nil {
				return err
			}
			return setAttrs(d, attrs, obj)
		},
		deletePath: pathTemplate("/api/v1/zones/{id}"),
	})
}

func resourceHost() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "zone_id").required().forceNew().skipCreate().desc("Zone containing the host."),
		field(kindString, "name").required().forceNew().desc("Host name."),
		field(kindString, "management_address").required().forceNew().validateWith(validateHostAddress).desc("Host management IP address."),
		field(kindString, "enrollment_token").computed().sensitive().desc("One-time host-agent enrollment token returned at registration."),
		field(kindInt, "expires_in_seconds").computed().desc("Enrollment token lifetime in seconds."),
		field(kindString, "state").computed().desc("Host state."),
		field(kindInt, "cpus").computed().desc("Reported CPU count."),
		field(kindInt, "memory_bytes").computed().desc("Reported memory in bytes."),
		field(kindString, "architecture").computed().desc("Reported host architecture."),
		field(kindBool, "kvm_available").computed().desc("Whether KVM is available."),
		field(kindString, "libvirt_version").computed().desc("Reported libvirt version."),
		field(kindString, "agent_version").computed().desc("Reported agent version."),
		field(kindString, "last_heartbeat_at").computed().desc("Last heartbeat timestamp."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Registers a LatticeVE compute host and issues a one-time enrollment token. Hosts are create-only through the current API.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/zones/{zone_id}/hosts/join"),
		createWrapper: "host",
		createExtras:  map[string]string{"enrollment_token": "enrollment_token", "expires_in_seconds": "expires_in_seconds"},
		readPath:      pathTemplate("/api/v1/zones/{zone_id}/hosts"),
		readWrapper:   "hosts",
		deleteNoop:    true,
		importFields:  []string{"zone_id"},
	})
}

func storagePoolBackendConfigFieldsFor(validate bool) []attrSpec {
	path := field(kindString, "path").optional()
	server := field(kindString, "server").optional()
	exportPath := field(kindString, "export_path").optional()
	mountOptions := field(kindString, "mount_options").optional()
	volumeGroup := field(kindString, "volume_group").optional()
	thinPool := field(kindString, "thin_pool").optional()
	monitors := field(kindString, "monitors").optional()
	cephPool := field(kindString, "ceph_pool").optional()
	cephUser := field(kindString, "ceph_user").optional()
	secretUUID := field(kindString, "secret_uuid").optional()
	if validate {
		path = path.validateWith(validateAbsolutePath(512))
		server = server.validateWith(validateText(255, false))
		exportPath = exportPath.validateWith(validateAbsolutePath(512))
		mountOptions = mountOptions.validateWith(validateText(512, false))
		volumeGroup = volumeGroup.validateWith(validateText(128, false))
		thinPool = thinPool.validateWith(validateText(128, false))
		monitors = monitors.validateWith(validateText(512, false))
		cephPool = cephPool.validateWith(validateText(128, false))
		cephUser = cephUser.validateWith(validateText(128, false))
		secretUUID = secretUUID.validateWith(validateUUIDString)
	}
	return []attrSpec{
		path.desc("Absolute host mount path (directory or NFS)."),
		server.desc("NFS server hostname or address."),
		exportPath.desc("Absolute NFS export path."),
		mountOptions.desc("NFS mount options."),
		volumeGroup.desc("LVM volume group."),
		thinPool.desc("LVM thin pool."),
		monitors.desc("Comma-separated Ceph monitor addresses."),
		cephPool.desc("Ceph RBD pool."),
		cephUser.desc("Ceph client user."),
		secretUUID.desc("Libvirt secret UUID."),
	}
}

func storagePoolBackendConfigReadFields() []attrSpec {
	return storagePoolBackendConfigFieldsFor(false)
}

func storagePoolBackendConfigFields() []attrSpec {
	fields := storagePoolBackendConfigFieldsFor(true)
	return append(fields, field(kindString, "ceph_secret").optional().sensitive().writeOnly().validateWith(validateText(512, false)).desc("CephX secret encrypted by the controller. Write-only; not stored in Terraform state."))
}

func resourceStoragePool() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "zone_id").required().forceNew().skipCreate().desc("Zone containing the pool."),
		field(kindString, "name").required().forceNew().desc("Storage pool name."),
		field(kindString, "backend").required().forceNew().validateWith(validation.StringInSlice([]string{"directory", "nfs", "lvm", "ceph"}, false)).desc("Storage backend: directory, nfs, lvm, or ceph."),
		field(kindBool, "shared").optional().computed().forceNew().desc("Whether the pool is shared across hosts in the zone. Defaults to true for nfs/ceph and false for directory/lvm."),
		field(kindListObject, "backend_config").optional().max(1).forceNew().singleObject().elem(storagePoolBackendConfigFields()...).desc("Backend-specific storage pool configuration. The Ceph secret is write-only and is never read back from the API."),
		field(kindBool, "has_secret").computed().desc("Whether a Ceph secret is stored."),
		field(kindInt, "capacity_bytes").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("Declared capacity in bytes."),
		field(kindInt, "available_bytes").computed().desc("Available capacity reported by the agent."),
		field(kindInt, "reserved_bytes").computed().desc("Reserved capacity."),
		field(kindString, "state").computed().desc("Pool state."),
		field(kindString, "last_reported_at").computed().desc("Last capacity report timestamp."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description:   "Registers a LatticeVE storage pool with backend-specific configuration. Storage pools are create-only through the current API.",
		attrs:         attrs,
		createPath:    pathTemplate("/api/v1/zones/{zone_id}/storage-pools"),
		createWrapper: "storage_pool",
		readPath:      pathTemplate("/api/v1/zones/{zone_id}/storage-pools"),
		readWrapper:   "storage_pools",
		deleteNoop:    true,
		importFields:  []string{"zone_id"},
	})
}

func resourceProviderNetwork() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "zone_id").required().forceNew().skipCreate().desc("Zone containing the provider network."),
		field(kindString, "name").required().forceNew().desc("Provider network name."),
		field(kindString, "physical_network").required().forceNew().validateWith(validateText(128, true)).desc("Physical network label, such as physnet1."),
		field(kindInt, "vlan_id").required().forceNew().validateWith(validation.IntBetween(0, 4094)).desc("VLAN ID."),
		field(kindInt, "mtu").required().forceNew().validateWith(validation.IntBetween(576, 9216)).desc("MTU."),
		field(kindString, "ipv4_cidr").optional().forceNew().validateWith(validateIPv4CIDR).desc("Optional IPv4 CIDR."),
		field(kindString, "ipv4_gateway").optional().forceNew().validateWith(validateIPv4Address).desc("Optional IPv4 gateway."),
		field(kindString, "ipv4_allocation_start").optional().validateWith(validateIPv4Address).desc("Optional IPv4 allocation range start. Can be updated in place while retaining all currently allocated IPs."),
		field(kindString, "ipv4_allocation_end").optional().validateWith(validateIPv4Address).desc("Optional IPv4 allocation range end. Can be updated in place while retaining all currently allocated IPs."),
		field(kindString, "ipv6_prefix").optional().forceNew().validateWith(validateIPv6Prefix64).desc("Optional IPv6 /64 prefix."),
		field(kindString, "ipv6_gateway").optional().forceNew().validateWith(validateIPv6Address).desc("Optional IPv6 gateway."),
		field(kindString, "state").optional().computed().skipCreate().validateWith(validation.StringInSlice([]string{"enabled", "disabled"}, false)).desc("Mapping state. New mappings start disabled; set enabled to activate."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	return newResource(resourceConfig{
		description: "Registers a LatticeVE provider network mapping. The state and IPv4 allocation pool range can be updated in place.",
		attrs:       attrs,
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			desired := toString(d.Get("state"))
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, resolvePath("/api/v1/zones/{zone_id}/provider-networks", d), payload, nil)
			if err != nil {
				return err
			}
			network, err := unwrapObject(data, "provider_network")
			if err != nil {
				return err
			}
			id, err := requireResourceID(network, "provider network")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, network); err != nil {
				return err
			}
			if desired != "" && desired != toString(network["state"]) {
				if _, err := client.Post(ctx, resolvePath("/api/v1/zones/{zone_id}/provider-networks/{id}/state", d), map[string]any{"state": desired}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		readPath:    pathTemplate("/api/v1/zones/{zone_id}/provider-networks"),
		readWrapper: "provider_networks",
		updateCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			if d.HasChanges("ipv4_allocation_start", "ipv4_allocation_end") {
				start := strings.TrimSpace(toString(d.Get("ipv4_allocation_start")))
				end := strings.TrimSpace(toString(d.Get("ipv4_allocation_end")))
				if start == "" || end == "" {
					return fmt.Errorf("both ipv4_allocation_start and ipv4_allocation_end must be set when updating the IPv4 allocation pool")
				}
				if _, err := client.Patch(ctx, resolvePath("/api/v1/zones/{zone_id}/provider-networks/{id}", d), map[string]any{
					"ipv4_allocation_start": start,
					"ipv4_allocation_end":   end,
				}); err != nil {
					return err
				}
			}
			if d.HasChange("state") {
				if _, err := client.Post(ctx, resolvePath("/api/v1/zones/{zone_id}/provider-networks/{id}/state", d), map[string]any{
					"state": toString(d.Get("state")),
				}, nil); err != nil {
					return err
				}
			}
			return nil
		},
		deleteNoop:   true,
		importFields: []string{"zone_id"},
	})
}

const maxTemplateImageBytes int64 = 32 << 30

func pathWithinRoot(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) && !filepath.IsAbs(rel)
}

// openTemplateImageFileInDir resolves and opens imageFile once, validates the
// opened descriptor, and re-checks that the path still resolves inside root to
// the same inode so a concurrent path swap cannot redirect the upload.
func openTemplateImageFileInDir(imageFile, root string, maxBytes int64) (*os.File, os.FileInfo, string, error) {
	if strings.TrimSpace(imageFile) == "" {
		return nil, nil, "", fmt.Errorf("image_file is empty")
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, "", fmt.Errorf("resolve provider working directory: %w", err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, nil, "", fmt.Errorf("resolve provider working directory: %w", err)
	}
	candidate := imageFile
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(absRoot, candidate)
	}
	absPath, err := filepath.Abs(candidate)
	if err != nil {
		return nil, nil, "", fmt.Errorf("resolve image_file path: %w", err)
	}
	resolvedPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("resolve image_file path: %w", err)
	}
	if !pathWithinRoot(resolvedRoot, resolvedPath) {
		return nil, nil, "", fmt.Errorf("image_file must be inside the provider working directory")
	}
	file, err := openImageFileNoFollow(resolvedPath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("open image_file: %w", err)
	}
	fail := func(err error) (*os.File, os.FileInfo, string, error) {
		_ = file.Close()
		return nil, nil, "", err
	}
	info, err := file.Stat()
	if err != nil {
		return fail(fmt.Errorf("stat image_file: %w", err))
	}
	if !info.Mode().IsRegular() {
		return fail(fmt.Errorf("image_file must be a regular file"))
	}
	if info.Size() <= 0 {
		return fail(fmt.Errorf("image_file must not be empty"))
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return fail(fmt.Errorf("image_file exceeds maximum upload size of %d bytes", maxBytes))
	}
	currentPath, err := filepath.EvalSymlinks(resolvedPath)
	if err != nil {
		return fail(fmt.Errorf("revalidate image_file path: %w", err))
	}
	if !pathWithinRoot(resolvedRoot, currentPath) {
		return fail(fmt.Errorf("image_file must be inside the provider working directory"))
	}
	currentInfo, err := os.Stat(currentPath)
	if err != nil {
		return fail(fmt.Errorf("stat image_file: %w", err))
	}
	if !os.SameFile(info, currentInfo) {
		return fail(fmt.Errorf("image_file changed while it was being validated"))
	}
	return file, info, resolvedPath, nil
}

func validateTemplateImageFileInDir(imageFile, root string, maxBytes int64) (string, os.FileInfo, error) {
	file, info, resolvedPath, err := openTemplateImageFileInDir(imageFile, root, maxBytes)
	if err != nil {
		return "", nil, err
	}
	_ = file.Close()
	return resolvedPath, info, nil
}

func openTemplateImageFile(imageFile string) (*os.File, os.FileInfo, string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, nil, "", fmt.Errorf("resolve provider working directory: %w", err)
	}
	return openTemplateImageFileInDir(imageFile, cwd, maxTemplateImageBytes)
}

func resourceTemplate() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").optional().forceNew().skipCreate().validateWith(validateUUIDString).desc("Project that owns a project-private template. Omit for a global template."),
		field(kindString, "name").required().forceNew().desc("Template name."),
		field(kindString, "image_ref").optional().computed().forceNew().validateWith(validateText(2048, true)).desc("Image reference (required for image_file or source_url)."),
		field(kindString, "os_type").optional().computed().forceNew().validateWith(validateText(128, true)).desc("Operating system type (required for image_file or source_url; defaults to linux for VM/snapshot exports)."),
		field(kindString, "format").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"raw", "firecracker_ext4"}, false)).desc("Template format: raw or firecracker_ext4. Defaults to raw for imports and is derived from the source VM or snapshot for exports."),
		field(kindString, "architecture").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"amd64", "arm64"}, false)).desc("CPU architecture: amd64 or arm64. Defaults to amd64 for imports and the host architecture for VM/snapshot exports."),
		field(kindString, "firmware").optional().computed().forceNew().validateWith(validation.StringInSlice([]string{"bios", "uefi", "uefi_secure"}, false)).desc("Default KVM guest firmware mode: bios, uefi, or uefi_secure. Derived from the source VM for VM/snapshot exports."),
		field(kindBool, "tpm_enabled").optional().computed().forceNew().desc("Enable emulated vTPM 2.0 by default for KVM VMs launched from this template. Derived from the source VM for VM/snapshot exports."),
		field(kindInt, "minimum_cpus").optional().computed().forceNew().validateWith(validation.IntAtLeast(1)).desc("Minimum vCPUs (required for image_file or source_url)."),
		field(kindInt, "minimum_memory_bytes").optional().computed().forceNew().validateWith(validation.IntAtLeast(1)).desc("Minimum memory in bytes (required for image_file or source_url)."),
		field(kindString, "image_file").optional().forceNew().notSent().inputOnly().desc("Optional local image file to upload during creation. Must be a regular non-empty file inside the provider working directory, up to 32 GiB; streams directly to the controller."),
		field(kindString, "source_url").optional().forceNew().sensitive().validateWith(validateTemplateSourceURL).desc("Optional public HTTPS URL (including presigned object-store URLs) to import asynchronously. Mutually exclusive with image_file, source_vm_id, and source_snapshot_id."),
		field(kindString, "source_sha256").optional().forceNew().validateWith(validateSHA256Hex).desc("Optional SHA-256 checksum verified by the controller before a URL import becomes ready."),
		field(kindInt, "raw_size_bytes").computed().desc("Imported raw image size."),
		field(kindString, "raw_sha256").computed().desc("Imported raw image SHA-256."),
		field(kindString, "source_vm_id").optional().computed().forceNew().validateWith(validateUUIDString).desc("Source stopped VM UUID to export into Secondary Storage as a reusable template. Requires project_id."),
		field(kindString, "source_snapshot_id").optional().forceNew().inputOnly().validateWith(validateUUIDString).desc("Ready VM snapshot UUID to export into Secondary Storage without stopping the live VM. Requires project_id."),
		field(kindString, "import_error").computed().desc("Bounded safe error for a failed URL import."),
		field(kindBool, "official_k3s").computed().desc("True for templates managed from the official LatticeVE K3s image catalog."),
		field(kindString, "k3s_version").computed().desc("K3s version embedded in an official K3s image template."),
		field(kindString, "kernel_version").computed().desc("Firecracker guest kernel version embedded in an official K3s image template."),
		field(kindString, "cilium_version").computed().desc("Pre-loaded Cilium CNI version embedded in an official K3s image template."),
		field(kindString, "state").computed().desc("Template state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description: "Registers a LatticeVE VM template, optionally uploads its raw image, and deletes unreferenced templates.",
		attrs:       attrs,
		timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(45 * time.Minute),
			Delete: schema.DefaultTimeout(15 * time.Minute),
		},
		createCustom: func(ctx context.Context, d *schema.ResourceData, client *Client) error {
			imageFile := strings.TrimSpace(toString(d.Get("image_file")))
			sourceURL := strings.TrimSpace(toString(d.Get("source_url")))
			sourceVMID := strings.TrimSpace(toString(d.Get("source_vm_id")))
			sourceSnapID := strings.TrimSpace(toString(d.Get("source_snapshot_id")))
			modes := 0
			for _, v := range []string{imageFile, sourceURL, sourceVMID, sourceSnapID} {
				if v != "" {
					modes++
				}
			}
			if modes != 1 {
				return fmt.Errorf("exactly one of image_file, source_url, source_vm_id, or source_snapshot_id must be set")
			}
			projectID := toString(d.Get("project_id"))
			if projectID != "" && !validUUID(projectID) {
				return fmt.Errorf("project_id must be a UUID")
			}
			if sourceVMID != "" || sourceSnapID != "" {
				if projectID == "" {
					return fmt.Errorf("project_id is required when exporting a template from source_vm_id or source_snapshot_id")
				}
				for _, name := range []string{"format", "firmware", "tpm_enabled"} {
					if attrExplicitlyConfigured(d, name) {
						return fmt.Errorf("%s is derived from the source VM or snapshot for template exports and cannot be set explicitly", name)
					}
				}
				payload := map[string]any{
					"name": toString(d.Get("name")),
				}
				if v := strings.TrimSpace(toString(d.Get("os_type"))); v != "" {
					payload["os_type"] = v
				}
				if v := strings.TrimSpace(toString(d.Get("architecture"))); v != "" {
					payload["architecture"] = v
				}
				if v := d.Get("minimum_cpus").(int); v > 0 {
					payload["minimum_cpus"] = v
				}
				if v := d.Get("minimum_memory_bytes").(int); v > 0 {
					payload["minimum_memory_bytes"] = v
				}
				var path string
				if sourceVMID != "" {
					path = resolvePath("/api/v1/projects/{project_id}/vms/", d) + sourceVMID + "/create-template"
				} else {
					path = resolvePath("/api/v1/projects/{project_id}/vm-snapshots/", d) + sourceSnapID + "/create-template"
				}
				data, err := client.Post(ctx, path, payload, nil)
				if err != nil {
					return err
				}
				template, err := unwrapObject(data, "template")
				if err != nil {
					return err
				}
				id, err := requireResourceID(template, "template")
				if err != nil {
					return err
				}
				d.SetId(id)
				if err := setAttrs(d, attrs, template); err != nil {
					return err
				}
				if toString(template["state"]) != "ready" {
					if _, err := waitForTemplateReady(ctx, client, d); err != nil {
						return fmt.Errorf("template %s export failed: %w", id, err)
					}
				}
				return nil
			}
			if strings.TrimSpace(toString(d.Get("image_ref"))) == "" || strings.TrimSpace(toString(d.Get("os_type"))) == "" ||
				d.Get("minimum_cpus").(int) < 1 || d.Get("minimum_memory_bytes").(int) < 1 {
				return fmt.Errorf("image_ref, os_type, minimum_cpus, and minimum_memory_bytes are required for image_file or source_url")
			}
			var image *os.File
			var imageInfo os.FileInfo
			if imageFile != "" {
				file, info, _, err := openTemplateImageFile(imageFile)
				if err != nil {
					return err
				}
				defer file.Close()
				image, imageInfo = file, info
			}
			payload, err := buildPayload(d, attrs)
			if err != nil {
				return err
			}
			data, err := client.Post(ctx, projectOrGlobalPath("/api/v1/templates", "/api/v1/projects/{project_id}/templates")(d), payload, nil)
			if err != nil {
				return err
			}
			template, err := unwrapObject(data, "template")
			if err != nil {
				return err
			}
			id, err := requireResourceID(template, "template")
			if err != nil {
				return err
			}
			d.SetId(id)
			if err := setAttrs(d, attrs, template); err != nil {
				return err
			}
			if image != nil {
				importPath := resolvePath("/api/v1/templates/{id}/import", d)
				if projectID != "" {
					importPath = resolvePath("/api/v1/projects/{project_id}/templates/{id}/import", d)
				}
				result, err := client.Upload(ctx, importPath, image, imageInfo.Size())
				if err != nil {
					return fmt.Errorf("template %s was created but image upload failed; the template remains in the controller: %w", id, err)
				}
				for _, name := range []string{"raw_size_bytes", "raw_sha256", "state"} {
					if value, ok := result[name]; ok {
						if err := setOneAttr(d, attrs, name, value); err != nil {
							return fmt.Errorf("template %s was created but upload response could not be recorded: %w", id, err)
						}
					}
				}
			} else if sourceURL != "" {
				if _, err := waitForTemplateReady(ctx, client, d); err != nil {
					return fmt.Errorf("template %s was created but URL import failed; the template remains in the controller: %w", id, err)
				}
			}
			return nil
		},
		readPath:    projectOrGlobalPath("/api/v1/templates", "/api/v1/projects/{project_id}/templates"),
		readWrapper: "templates",
		deletePath:  projectOrGlobalPath("/api/v1/templates/{id}", "/api/v1/projects/{project_id}/templates/{id}"),
		importCustom: func(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
			parts := strings.Split(d.Id(), "/")
			switch len(parts) {
			case 1:
				if !validUUID(parts[0]) {
					return nil, fmt.Errorf("expected import ID <template-id> or <project-id>/<template-id>")
				}
				d.SetId(parts[0])
			case 2:
				if !validUUID(parts[0]) {
					return nil, fmt.Errorf("expected import ID <template-id> or <project-id>/<template-id>")
				}
				if !validUUID(parts[1]) {
					return nil, fmt.Errorf("expected import ID <template-id> or <project-id>/<template-id>")
				}
				if err := d.Set("project_id", parts[0]); err != nil {
					return nil, err
				}
				d.SetId(parts[1])
			default:
				return nil, fmt.Errorf("expected import ID <template-id> or <project-id>/<template-id>")
			}
			return []*schema.ResourceData{d}, nil
		},
	})
	res.CustomizeDiff = func(ctx context.Context, d *schema.ResourceDiff, meta any) error {
		if d.Id() == "" {
			modes := 0
			unknown := false
			for _, k := range []string{"image_file", "source_url", "source_vm_id", "source_snapshot_id"} {
				if !d.NewValueKnown(k) {
					unknown = true
					continue
				}
				if strings.TrimSpace(toString(d.Get(k))) != "" {
					modes++
				}
			}
			if !unknown && modes != 1 {
				return fmt.Errorf("exactly one of image_file, source_url, source_vm_id, or source_snapshot_id must be set")
			}
			if modes > 1 {
				return fmt.Errorf("exactly one of image_file, source_url, source_vm_id, or source_snapshot_id must be set")
			}
			if strings.TrimSpace(toString(d.Get("source_vm_id"))) != "" || strings.TrimSpace(toString(d.Get("source_snapshot_id"))) != "" {
				if d.NewValueKnown("project_id") && strings.TrimSpace(toString(d.Get("project_id"))) == "" {
					return fmt.Errorf("project_id is required when exporting a template from source_vm_id or source_snapshot_id")
				}
				for _, name := range []string{"format", "firmware", "tpm_enabled"} {
					if attrExplicitlyConfigured(d, name) {
						return fmt.Errorf("%s is derived from the source VM or snapshot for template exports and cannot be set explicitly", name)
					}
				}
			}
		}
		return nil
	}
	return res
}

func instanceTypeAttrs() []attrSpec {
	return []attrSpec{
		idAttr(),
		field(kindString, "project_id").optional().forceNew().skipCreate().desc("Project that owns a project-private instance type. Omit for a global instance type."),
		field(kindString, "name").required().forceNew().desc("Instance type name."),
		field(kindInt, "cpus").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("vCPU count."),
		field(kindInt, "memory_bytes").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("Memory in bytes."),
		field(kindInt, "root_disk_bytes").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("Root disk size in bytes."),
		field(kindString, "state").computed().desc("Instance type state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
}

func resourceInstanceType() *schema.Resource {
	res := newResource(resourceConfig{
		description:   "Manages a LatticeVE instance type (compute size). Both global and project-private instance types support deletion when unused.",
		attrs:         instanceTypeAttrs(),
		createPath:    projectOrGlobalPath("/api/v1/instance-types", "/api/v1/projects/{project_id}/instance-types"),
		createWrapper: "instance_type",
		readPath:      projectOrGlobalPath("/api/v1/instance-types", "/api/v1/projects/{project_id}/instance-types"),
		readWrapper:   "instance_types",
		deletePath:    projectOrGlobalPath("/api/v1/instance-types/{id}", "/api/v1/projects/{project_id}/instance-types/{id}"),
		importCustom:  projectScopedImport("instance-type"),
	})
	return res
}

func resourceVMOffering() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").optional().forceNew().skipCreate().desc("Project that owns a project-private offering. Omit for a global offering."),
		field(kindString, "name").required().forceNew().desc("Offering name."),
		field(kindInt, "cpus").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("vCPU count."),
		field(kindInt, "memory_bytes").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("Memory in bytes."),
		field(kindInt, "root_disk_bytes").required().forceNew().validateWith(validation.IntAtLeast(1)).desc("Root disk size in bytes."),
		field(kindString, "state").computed().desc("Offering state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description:   "Deprecated: use `latticeve_instance_type` instead. Manages a LatticeVE VM offering. Both global and project-private offerings support deletion when unused.",
		attrs:         attrs,
		createPath:    projectOrGlobalPath("/api/v1/vm-offerings", "/api/v1/projects/{project_id}/vm-offerings"),
		createWrapper: "offering",
		readPath:      projectOrGlobalPath("/api/v1/vm-offerings", "/api/v1/projects/{project_id}/vm-offerings"),
		readWrapper:   "offerings",
		deletePath:    projectOrGlobalPath("/api/v1/vm-offerings/{id}", "/api/v1/projects/{project_id}/vm-offerings/{id}"),
		importCustom:  projectScopedImport("vm-offering"),
	})
	res.DeprecationMessage = "Deprecated: use latticeve_instance_type instead."
	return res
}

func networkProfileAttrs() []attrSpec {
	return []attrSpec{
		idAttr(),
		field(kindString, "project_id").optional().forceNew().skipCreate().desc("Project that owns a project-private network profile. Omit for a global network profile."),
		field(kindString, "name").required().forceNew().desc("Network profile name."),
		field(kindString, "topology").required().forceNew().validateWith(validation.StringInSlice([]string{"l2", "routed"}, false)).desc("Network topology: l2 or routed."),
		field(kindBool, "ipv4_enabled").required().forceNew().desc("Enable IPv4."),
		field(kindBool, "ipv6_enabled").required().forceNew().desc("Enable IPv6."),
		field(kindBool, "dhcp4_enabled").required().forceNew().desc("Enable DHCPv4."),
		field(kindBool, "dhcp6_enabled").required().forceNew().desc("Enable DHCPv6."),
		field(kindBool, "ra_enabled").required().forceNew().desc("Enable router advertisements."),
		field(kindString, "state").computed().desc("Network profile state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
}

func resourceNetworkProfile() *schema.Resource {
	res := newResource(resourceConfig{
		description:   "Deprecated: configure `topology`, `dhcp4_enabled`, `dhcp6_enabled`, and `ra_enabled` directly on `latticeve_network` instead. Creates a LatticeVE network profile (topology and IP/DHCP capabilities). Global network profiles are create-only; project-private network profiles support deletion when unused.",
		attrs:         networkProfileAttrs(),
		createPath:    projectOrGlobalPath("/api/v1/network-profiles", "/api/v1/projects/{project_id}/network-profiles"),
		createWrapper: "network_profile",
		readPath:      projectOrGlobalPath("/api/v1/network-profiles", "/api/v1/projects/{project_id}/network-profiles"),
		readWrapper:   "network_profiles",
		deleteNoop:    true,
		importCustom:  projectScopedImport("network-profile"),
	})
	res.DeprecationMessage = "Deprecated: configure topology, dhcp4_enabled, dhcp6_enabled, and ra_enabled directly on latticeve_network instead."
	res.DeleteContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		projectID := strings.TrimSpace(toString(d.Get("project_id")))
		if projectID == "" {
			d.SetId("")
			return diag.Diagnostics{{
				Severity: diag.Warning,
				Summary:  "Global network profile removed from state only",
				Detail:   "The LatticeVE API does not expose a delete operation for global network profiles. The network profile remains in the controller.",
			}}
		}
		client := meta.(*Client)
		path := "/api/v1/projects/" + url.PathEscape(projectID) + "/network-profiles/" + url.PathEscape(d.Id())
		if err := client.Delete(ctx, path); err != nil && !isNotFound(err) {
			return diag.FromErr(err)
		}
		d.SetId("")
		return nil
	}
	return res
}

func resourceNetworkOffering() *schema.Resource {
	attrs := []attrSpec{
		idAttr(),
		field(kindString, "project_id").optional().forceNew().skipCreate().desc("Project that owns a project-private offering. Omit for a global offering."),
		field(kindString, "name").required().forceNew().desc("Offering name."),
		field(kindString, "topology").required().forceNew().validateWith(validation.StringInSlice([]string{"l2", "routed"}, false)).desc("Network topology: l2 or routed."),
		field(kindBool, "ipv4_enabled").required().forceNew().desc("Enable IPv4."),
		field(kindBool, "ipv6_enabled").required().forceNew().desc("Enable IPv6."),
		field(kindBool, "dhcp4_enabled").required().forceNew().desc("Enable DHCPv4."),
		field(kindBool, "dhcp6_enabled").required().forceNew().desc("Enable DHCPv6."),
		field(kindBool, "ra_enabled").required().forceNew().desc("Enable router advertisements."),
		field(kindString, "state").computed().desc("Offering state."),
		field(kindString, "created_at").computed().desc("Creation timestamp."),
		field(kindString, "updated_at").computed().desc("Update timestamp."),
	}
	res := newResource(resourceConfig{
		description:   "Deprecated: configure `topology`, `dhcp4_enabled`, `dhcp6_enabled`, and `ra_enabled` directly on `latticeve_network` instead. Creates a LatticeVE network offering. Global offerings are create-only; project-private offerings support deletion when unused.",
		attrs:         attrs,
		createPath:    projectOrGlobalPath("/api/v1/network-offerings", "/api/v1/projects/{project_id}/network-offerings"),
		createWrapper: "offering",
		readPath:      projectOrGlobalPath("/api/v1/network-offerings", "/api/v1/projects/{project_id}/network-offerings"),
		readWrapper:   "offerings",
		importCustom:  projectScopedImport("network-offering"),
	})
	res.DeprecationMessage = "Deprecated: configure topology, dhcp4_enabled, dhcp6_enabled, and ra_enabled directly on latticeve_network instead."
	res.DeleteContext = func(ctx context.Context, d *schema.ResourceData, meta any) diag.Diagnostics {
		projectID := strings.TrimSpace(toString(d.Get("project_id")))
		if projectID == "" {
			d.SetId("")
			return diag.Diagnostics{{
				Severity: diag.Warning,
				Summary:  "Global network offering removed from state only",
				Detail:   "The LatticeVE API does not expose a delete operation for global network offerings. The offering remains in the controller.",
			}}
		}
		client := meta.(*Client)
		path := "/api/v1/projects/" + url.PathEscape(projectID) + "/network-offerings/" + url.PathEscape(d.Id())
		if err := client.Delete(ctx, path); err != nil && !isNotFound(err) {
			return diag.FromErr(err)
		}
		d.SetId("")
		return nil
	}
	return res
}

func projectScopedImport(kind string) schema.StateContextFunc {
	return func(ctx context.Context, d *schema.ResourceData, meta any) ([]*schema.ResourceData, error) {
		parts := strings.Split(d.Id(), "/")
		switch len(parts) {
		case 1:
			d.SetId(parts[0])
		case 2:
			if err := d.Set("project_id", parts[0]); err != nil {
				return nil, err
			}
			d.SetId(parts[1])
		default:
			return nil, fmt.Errorf("expected import ID <%s-id> or <project-id>/<%s-id>", kind, kind)
		}
		return []*schema.ResourceData{d}, nil
	}
}
