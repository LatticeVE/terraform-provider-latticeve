# Register an existing SSH public key (omit public_key to generate a new Ed25519 keypair)
resource "latticeve_ssh_key" "deploy" {
  project_id = latticeve_project.example.id
  name       = "deploy-key"
  public_key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExamplePublicKeyMaterialForLatticeVE deploy@example.com"
}
