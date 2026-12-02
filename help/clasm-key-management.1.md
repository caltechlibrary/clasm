%clasm-key-management(1) user manual | version {version} {release_hash}
% R. S. Doiel
% {release_date}

# NAME

clasm-key-management -- EC2 SSH key pairs

# SYNOPSIS

clasm key-management

clasm key-management show-key-pairs [-text|-json|-jsonl]

# DESCRIPTION

The Key Management domain lists, creates, imports and deletes EC2 key pairs across
the configured regions. Its menu is Show Key Pairs, Create Key Pair, Import Key
Pair and Delete Key Pair; all but the listing are interactive only.

Create Key Pair
: Picks a region, generates an ED25519 key pair through AWS and saves the private
  key to ~/.ssh/NAME.pem with mode 0600.

Import Key Pair
: Registers an existing public key, a local .pub file and not a private key, with
  AWS. If only the private key exists, make the public half with
  `ssh-keygen -y -f PRIVATE-KEY > file.pub`. The file is checked to be a
  well-formed SSH public key before AWS is called.

Delete Key Pair
: Warns about instances launched with the key pair (they keep running; the key
  pair cannot be used for new launches) and needs the exact name typed.

# COMMANDS

show-key-pairs [-text|-json|-jsonl]
: List the key pairs. With no option it opens the interactive view.

# OPTIONS

-text, -json, -jsonl
: The output format (clasm-cli(7)).

# EXIT STATUS

See clasm-exit-codes(7).

# EXAMPLES

    clasm key-management show-key-pairs -json

# SEE ALSO

clasm(1), clasm-cli(7), clasm-exit-codes(7)
