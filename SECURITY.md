# Reporting a security issue

Please [report a vulnerability privately](https://github.com/tamurtariq/procbox/security/advisories/new) for unintended cross-user access, termination of unrelated processes, or command execution outside the requested invocation. Include the version, OS and kernel build and smallest safe example. Remove credentials and private paths.

The current alpha is for development machines. ProcBox runs commands with your privileges. Use trusted commands and repositories. Any process running as your operating system user should be considered able to read and control your active jobs. Logs can contain secrets.
