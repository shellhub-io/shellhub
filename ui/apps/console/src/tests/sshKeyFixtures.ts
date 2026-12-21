/**
 * A 1024-bit DSA key in PEM, from `openssl dsaparam -genkey`. sshpk parses it, but the web
 * terminal cannot sign with it.
 */
export const DSA_PRIVATE_KEY = `-----BEGIN DSA PRIVATE KEY-----
MIIBygIBAAKBgQDP7t2uRGxbmUKobeoPYX4/a74SmoV2BjAwi9aPKNRJcONfrI5i
0LV0ejMsTAR3KwBQS+ZUtC2K2mL45P3W+9mq5S7AMh3oAKAY6FpWx2ygbQxNJkgp
4PBegKOJOczzKStJVVUVPhCRg9gny+AuEZDDRywwc7ESls7mrt5Iift3cwIdAJ0f
YsJsZXnVg4K7VF43K/pcl5Lzhk2kvHCtez0CgYBKZ+KtNasU8eyxzRe7tyRu5M9s
lW3wtkRWFA65RU8pqYIHu1JjGAMuvgGRhO5XlCANaQqiwmocwJysFtKvs+fKmp80
+kQKj/CnoZT5RU7Cn1njTHfYDTfLEkQFB8s0g+63CVGLYGcFiqH5ETOFT5e9OfDR
9iLZDIdWSoLJU9Hu1wKBgDxSEAvtOn5BZFA9ixT2dgh7hfO0mhrYwm9ZOjDkZWFs
bcb0ZrtvQacbKKBcj/VgvmhoHJj4QDZKqTfMmG86/HicEndFapUMJW/eFQX69lAq
YZoeEn2Chi+BqxJSNWXeEMxzVWbPPjzLuccxy0iyPgDeN60UdVXRJmgAdpClhfQj
AhwmrNdr5cj4QRUh9SJDBs3hnzx/mjSBfVtxfV1H
-----END DSA PRIVATE KEY-----`;

/**
 * DSA_PRIVATE_KEY encrypted with AES-128 under ENCRYPTED_KEY_PASSPHRASE. sshpk reports its type
 * only once the passphrase decrypts it.
 */
export const DSA_ENCRYPTED_KEY = `-----BEGIN DSA PRIVATE KEY-----
Proc-Type: 4,ENCRYPTED
DEK-Info: AES-128-CBC,7E814F2D7AC0CD853910CCCCB66C320B

x4UQY50C77r//yz+62INTIJ+pAeerwYnAnatqFtW2cRhfu8Fuv8OyT2NfAK+kmOi
8l83U5d5rVrl1NVYzg/twmsiNBOdkSskkx4VjaS451kVsJ8ZjBBDoPyAaakvDR6m
mhyHBejvliUKptQ7ClZrdS3EkjpzOBtfb3NUlB/DtHEgtGK41TlbbVKH6wFHtabD
U98ldGd+s5I0rByys6ptlEAqs2qxsb5Hs1fE5jN15h2Ll3ZtwiIT5XH3GMfYYgzH
VPsPfdb/VXz7rXh8pG2v9mxiES4A+X8BFdCeu4pXWvXRGb7OCrhzrhtTveVq2ZvQ
5KFBWGLJfuyX52CJFoVIEwh5FgBh8SGzz++JXg7OG45ltQKYijVN23myRC3Uqte1
1TuFSc5W22kxcpZW9473DSEc8Oyq+YGy58r+35/Xyl3G7K4lVYyDr7LiIYAwdtsR
JVGlAF0Hi2qdHLSz7AvcR3Nn3FuocaFvJxQk3WHOof4/oe3fYXOZDjxxYNZ2H0AW
XvBrhJnmMSrgPY9AvMatDhra8PWgsg/fMZlVxfy0fCCJpqoPzSCOfJTvp76QTnuP
4PnzYaiBYyfU/azZaw2JwYZR1giYdgrynfDPTe0/eGg=
-----END DSA PRIVATE KEY-----`;

/** An RSA 2048 private key in OpenSSH format, made with ssh-keygen for tests only. */
export const RSA_PRIVATE_KEY = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAABFwAAAAdzc2gtcn
NhAAAAAwEAAQAAAQEAyhBNwbjqaHDTBXC+Oib7K3CM1Wr2Y14m5hCaBPvnNnuPuVLEPBG3
kc9pe9/pYdCA3t5MCI+xJcz1d2rk/REsP3f3kkwCpUZR1AAfhuB9J2sPb1oj+MnEyhu6vr
oGus8vY8VmyEyAd+CFeheudfRRnFe083NKYzPJIsIskae+whvTrr8FTC/3n543I8eigL4G
45xzi2KadH+jpdWh3j6vrxo2cimJ0d53xfhZcSOFoeJ5FYNheIff/Tohx56+YkUWVHa849
7SOVSiRV8vID0aCMM139Epip6P/lwevnkT5t64hpd1oLtt2pKUqmHXGuUTWX6Uj51hagdd
csi8/deVJQAAA8gocJc1KHCXNQAAAAdzc2gtcnNhAAABAQDKEE3BuOpocNMFcL46JvsrcI
zVavZjXibmEJoE++c2e4+5UsQ8EbeRz2l73+lh0IDe3kwIj7ElzPV3auT9ESw/d/eSTAKl
RlHUAB+G4H0naw9vWiP4ycTKG7q+uga6zy9jxWbITIB34IV6F6519FGcV7Tzc0pjM8kiwi
yRp77CG9OuvwVML/efnjcjx6KAvgbjnHOLYpp0f6Ol1aHePq+vGjZyKYnR3nfF+FlxI4Wh
4nkVg2F4h9/9OiHHnr5iRRZUdrzj3tI5VKJFXy8gPRoIwzXf0SmKno/+XB6+eRPm3riGl3
Wgu23akpSqYdca5RNZfpSPnWFqB11yyLz915UlAAAAAwEAAQAAAQBA9Cq6qkGX3yTGa+6K
bPtyhFSRSjf3y00/yXhpP7ycc+3IigWQtbVHxt/GtTyld8vlWJoiamZsm00Q3SjM/Nc3c8
3+ljaHgGpPdtarmcBBipXEmrpTgDClM3K9WrlNFcrLDKq0mnr1jhP6ImCvhCEz27HMTHRO
HVh7tuVy0PRuGsdSYcA6NR40jL4UawlFQ2yQGZgCRKWPLwXsUbSCpM2KcYR7F93oFyRV8n
aIeIk16uWOWspSy1rxQTOLkB7sgns0ywo6QdhhQfWRpuOx7m8xtDNJxEwBHHy3ScGlSejR
q6ZkCIc4eRqPQlxGjGy8pDwwg2NwueQn+J7SdOIH+wHFAAAAgHkWfOPO7WEWy+vvJAN+OZ
hstL6VcswMi0WUy0CxQmJcb9Ooj+6L5IRLU8rccsaDhM6V0Z3/w+sdfX58OoSx8NISCjyb
1uJXkasUxEM80cRUNUkk0ZGgBraBlHgpE/aP8O9OOdDPhMCrZmoI6SyNd4E/MhnCWDQBWn
PRabecsScQAAAAgQDyqqLBwueLgaroErwFLZaEDTfasG9pElTwiQ0Ai0SvVaUgJZsn4lUd
+EUtZ89GFhvpgGVZlx656PhrOi2kzMzqJluV0T2yBXj7+AjzaL7yaos13Ye7rtHomnMKzH
7Ow+6TSMr+02XM6eRGfPS0nj688jXJAEgWZsC6pJ6KYTMQOwAAAIEA1SqLnVmbiPT/831H
ekaRolDw5j0wRPx5Z6ukyOLGq5m3AtMYfJjYfVu7QlwkYvNX47fFD1WlTYpbfUKURfEsZe
Kd3kfKz4B4a79sdFupKHqodtQm31m+8udZh9XjZjTU8v95O+P+VJYp7ir8yemNvphh45UZ
6LglBt+quGp9+h8AAAAQbHVpemhmNDJAYXNwaXJlNQECAw==
-----END OPENSSH PRIVATE KEY-----`;

/** The passphrase that decrypts every *_ENCRYPTED_KEY fixture in this file. */
export const ENCRYPTED_KEY_PASSPHRASE = "secret123";

/** An Ed25519 private key in OpenSSH format, made with ssh-keygen for tests only. */
export const ED25519_PRIVATE_KEY = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACDEA2hVbe89aWtEu5lfi1/6jwsLcQR+xSw05ml6lQ1NJwAAAJig+OfcoPjn
3AAAAAtzc2gtZWQyNTUxOQAAACDEA2hVbe89aWtEu5lfi1/6jwsLcQR+xSw05ml6lQ1NJw
AAAECFbTseFm8LyJakOYHfUn0yPPfBJulXelhjfPv1iW0JRsQDaFVt7z1pa0S7mV+LX/qP
CwtxBH7FLDTmaXqVDU0nAAAAEGx1aXpoZjQyQGFzcGlyZTUBAgMEBQ==
-----END OPENSSH PRIVATE KEY-----`;

/**
 * An Ed25519 private key in OpenSSH format, encrypted with aes256-ctr under
 * ENCRYPTED_KEY_PASSPHRASE. It is a different key from ED25519_PRIVATE_KEY.
 */
export const ED25519_ENCRYPTED_KEY = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAACmFlczI1Ni1jdHIAAAAGYmNyeXB0AAAAGAAAABCbK93oo1
vNPXO72fUi8VWlAAAAGAAAAAEAAAAzAAAAC3NzaC1lZDI1NTE5AAAAILHBFe9KWaIvJIaB
hfmdz/we7LCGSzk7O4IxoFf7/4RyAAAAoPLCNp8d4HDzALhi3Z2PlxJ67mnZ3XUTgfrXxF
6kB2VxXTohWOPPp0h5hyLhiD+VsXt/iDAiFp/wavhFrxhWSJLLmCAIpajCnGw12Rsi9QH+
GkE70ctnQuo+5POhex1UuvPQURGQr0chUy88oLjb0PHS4aiLQs6z7NTIdmUug5w3dz1IgK
5zL4wYcw95UO/AcHqh3dt4o5XFwB7G1iLu5tA=
-----END OPENSSH PRIVATE KEY-----`;

/** The MD5 fingerprint ssh-keygen gives for RSA_PRIVATE_KEY. */
export const RSA_FINGERPRINT =
  "8d:c7:f8:50:97:cc:36:31:8c:67:3e:25:97:9f:26:a6";

/** The MD5 fingerprint of ED25519_PRIVATE_KEY. */
export const ED25519_FINGERPRINT =
  "e1:58:a7:97:cc:73:e9:ae:b3:1e:32:e1:f9:02:6e:9a";

/** The MD5 fingerprint of ED25519_ENCRYPTED_KEY, once decrypted. */
export const ED25519_ENCRYPTED_FINGERPRINT =
  "7f:00:65:fe:dd:f9:8b:ff:2f:83:0b:e3:50:78:43:eb";

/** The public half of ED25519_PRIVATE_KEY as an authorized_keys line. */
export const ED25519_PUBLIC_KEY =
  "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMQDaFVt7z1pa0S7mV+LX/qPCwtxBH7FLDTmaXqVDU0n test@host";
