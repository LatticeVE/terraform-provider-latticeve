resource "latticeve_project" "example" {
  account_id = latticeve_account.example.id
  name       = "production"

  quotas = {
    instances     = 20
    vcpus         = 80
    memory_bytes  = 171798691840  # 160 GiB
    storage_bytes = 2199023255552 # 2 TiB
    public_ipv4   = 8
  }
}
