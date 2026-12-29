resource "latticeve_iso" "installer" {
  project_id = latticeve_project.example.id
  name       = "almalinux-10-boot"
  url        = "https://repo.almalinux.org/almalinux/10/isos/x86_64/AlmaLinux-10-latest-x86_64-boot.iso"
  os_type    = "linux"
  bootable   = true
  vm_id      = latticeve_vm.web.id
}
