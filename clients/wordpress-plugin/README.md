# WordPress / WooCommerce

Use the official plugin **Lynbro Danadresse** from wordpress.org:

https://wordpress.org/plugins/lynbro-danadresse/

It adds Danish address autocomplete and validation to WooCommerce checkout (classic and
block), Contact Form 7, Gravity Forms, WPForms, Fluent Forms, Elementor, GiveWP,
Forminator and more, with a nonce-protected, rate-limited server proxy so the API key
never reaches the browser.

Install: *Plugins → Add New → search "Lynbro Danadresse" → Install → Activate*, then paste
your API key from https://danadresse.dk/dashboard/keys under *Settings → Danadresse*.

The earlier 0.1.0 code that lived in this folder is retired (its REST proxy had no
permission check and could be used to spend a shop's quota).
