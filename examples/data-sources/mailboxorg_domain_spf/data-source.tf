data "mailboxorg_domain_spf" "example" {
  domain = "example.com"
}

output "expected_spf" {
  value = data.mailboxorg_domain_spf.example.spf_should
}
