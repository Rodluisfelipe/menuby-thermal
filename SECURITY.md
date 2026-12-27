# Security

Please report vulnerabilities in private: *Security → Report a vulnerability* in this repository. Do not open a public issue.

This program installs with administrator rights and can update itself, so these rules matter:

- An update needs an Ed25519 signature that matches the key in `internal/update/update.pub`, and must be newer than the installed version.
- The private key is never in the repository.
- Driver files are prepared in a folder that only administrators can write to.
- Windows libraries are loaded only from the system folder.
