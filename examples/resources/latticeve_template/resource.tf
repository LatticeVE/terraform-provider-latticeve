# Global template imported asynchronously from an HTTPS URL
resource "latticeve_template" "ubuntu" {
  name                 = "ubuntu-24.04"
  image_ref            = "ubuntu:24.04"
  os_type              = "linux"
  format               = "raw"
  minimum_cpus         = 1
  minimum_memory_bytes = 536870912 # 512 MiB
  source_url           = "https://images.example.com/ubuntu-24.04-raw.img"
  source_sha256        = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
}

# Project-private Firecracker ext4 template uploaded from a local file
resource "latticeve_template" "firecracker_k3s" {
  project_id           = latticeve_project.example.id
  name                 = "almalinux10-k3s-fc"
  image_ref            = "almalinux10-k3s:v1.32.3"
  os_type              = "linux"
  format               = "firecracker_ext4"
  minimum_cpus         = 2
  minimum_memory_bytes = 2147483648 # 2 GiB
  image_file           = "${path.module}/images/almalinux10-k3s.ext4"
}
