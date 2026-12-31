data "latticeve_secondary_storage" "current" {}

output "secondary_storage_summary" {
  value = {
    state           = data.latticeve_secondary_storage.current.state
    path            = data.latticeve_secondary_storage.current.path
    filesystem_type = data.latticeve_secondary_storage.current.filesystem_type
    remote          = data.latticeve_secondary_storage.current.remote
    available_bytes = data.latticeve_secondary_storage.current.available_bytes
    templates_count = data.latticeve_secondary_storage.current.templates_count
    isos_count      = data.latticeve_secondary_storage.current.isos_count
  }
}
