# Increase this number to change the password: a new value is generated and sent
# in the same apply, then Polyfin signs the account out of all its devices.
locals {
  svc_music_assistant_password_version = 1
}

# random_password keeps its result in the state; see the second account for a
# password that enters no state at all.
resource "random_password" "svc_music_assistant" {
  length  = 32
  special = false
  keepers = { version = local.svc_music_assistant_password_version }
}

resource "polyfin_user" "svc_music_assistant" {
  name                = "svc-music-assistant"
  password_wo         = random_password.svc_music_assistant.result
  password_wo_version = local.svc_music_assistant_password_version
  is_administrator    = false
  is_hidden           = true

  # Music Assistant treats tracks as unavailable without the download permission.
  enable_content_downloading = true
}

# The value comes from outside at each run, for example
# TF_VAR_svc_example_password="fictitious-value-only", and enters no state.
variable "svc_example_password" {
  type      = string
  ephemeral = true
  sensitive = true
}

resource "polyfin_user" "svc_example" {
  name                = "svc-example"
  password_wo         = var.svc_example_password
  password_wo_version = 1
  is_administrator    = false
  is_hidden           = true
}
