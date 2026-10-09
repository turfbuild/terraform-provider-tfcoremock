provider "tfcoremock" {
  requires_replace_unfiltered = true
}

resource "tfcoremock_force_new" "test" {
  name  = "two"
  image = "second"
}
