# Deprecated: use latticeve_instance_type instead.
resource "latticeve_vm_offering" "small" {
  name            = "small-2c-2g"
  cpus            = 2
  memory_bytes    = 2147483648  # 2 GiB
  root_disk_bytes = 21474836480 # 20 GiB
}
