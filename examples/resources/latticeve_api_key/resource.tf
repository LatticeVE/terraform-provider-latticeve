resource "latticeve_api_key" "ci" {
  name            = "github-actions-ci"
  expires_in_days = 90
}
