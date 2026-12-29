terraform {
  required_providers {
    latticeve = {
      source = "latticeve/latticeve"
    }
  }
}

provider "latticeve" {
  endpoint = "https://latticeve.example.com:8443"
  api_key  = var.latticeve_api_key
  ca_cert  = file("${path.module}/controller-ca.pem")
}
