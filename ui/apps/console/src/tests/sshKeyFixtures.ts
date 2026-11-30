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
 * DSA_PRIVATE_KEY encrypted with AES-128 under the passphrase "secret123". sshpk reports its type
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
