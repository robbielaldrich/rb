# download card list
download-cards:
    go run ./cmd/rb download-cards -out cards/

collect *filters:
    # filters are set labels, domains and rarities, in any order: `just collect UNL common`
    go run ./cmd/rb collect -catalog-file cards/cards.json -collection-file collection/collection.json {{filters}}

collection-stats:
    go run ./cmd/rb collection-stats -catalog-file cards/cards.json -collection-file collection/collection.json

missing *filters:
    # filters are set labels, domains and rarities, in any order: `just missing VEN chaos epic`
    go run ./cmd/rb missing -catalog-file cards/cards.json -collection-file collection/collection.json {{filters}}

# the rulings block stops to review any rulings not yet decided on: `just gen-anki -only rulings`
gen-anki *flags:
    go run ./cmd/rb gen-anki -catalog-file cards/cards.json -image-dir cards/images -rulings-file rules/rulings.json -review-file rules/anki-review.json -out anki/ {{flags}}

# copy the generated card images into Anki's media folder, before importing the decks
add-anki-media *flags:
    go run ./cmd/rb add-anki-media -media-dir anki/media {{flags}}

# save every decklist copied to the clipboard, until ctrl+c
watch-decks *flags:
    go run ./cmd/rb watch-decks -catalog-file cards/cards.json -sets-file cards/sets.json -decks-file decks/decks.json {{flags}}

# find the cards each ruling's question names, for the rules tab to show
gen-rules-cards:
    go run ./cmd/rb gen-rules-cards -rulings-file rules/rulings.json -catalog-file cards/cards.json -out rules/ruling-cards.json

validate set="":
    go run ./cmd/rb validate -collection-file collection/collection.json {{set}}

# build the web app's pages, which the server carries in its binary
build-web:
    cd web && npm ci --no-audit --no-fund && npm run build

# run the web app in the foreground, at http://localhost:8080
# it has no login, so it only answers this machine; `sudo tailscale serve --bg 8080` puts it on the tailnet over https
# needs a GitHub token that can write this repo's contents in ~/.config/rb/github-token
serve addr="127.0.0.1:8080": build-web
    go run ./cmd/serve -addr {{addr}}

# keep the web app up as a systemd user service that starts at boot and restarts on failure; rerun to pick up changes
install-service addr="127.0.0.1:8080": build-web
    #!/usr/bin/env bash
    set -euo pipefail
    bin="$HOME/.local/bin/rb-serve"
    unit="$HOME/.config/systemd/user/rb-serve.service"
    if [ ! -s "$HOME/.config/rb/github-token" ]; then
        echo "put a GitHub token that can write this repo's contents in ~/.config/rb/github-token first" >&2
        exit 1
    fi
    mkdir -p "$(dirname "$bin")" "$(dirname "$unit")"
    go build -o "$bin" ./cmd/serve
    cat > "$unit" <<EOF
    [Unit]
    Description=rb web app

    [Service]
    ExecStart=$bin -addr {{addr}}
    Restart=always
    RestartSec=5

    [Install]
    WantedBy=default.target
    EOF
    systemctl --user daemon-reload
    systemctl --user enable rb-serve
    systemctl --user restart rb-serve
    # Without lingering, user services wait for a login after each boot.
    if [ "$(loginctl show-user "$USER" -p Linger --value)" != yes ]; then
        loginctl enable-linger "$USER" 2>/dev/null || sudo loginctl enable-linger "$USER"
    fi
    sleep 3
    if ! systemctl --user is-active --quiet rb-serve; then
        journalctl --user -u rb-serve -n 5 --no-pager
        echo "rb-serve did not start; it will keep retrying every 5s" >&2
        exit 1
    fi
    echo "rb-serve is running on {{addr}}; logs: journalctl --user -u rb-serve"

uninstall-service:
    -systemctl --user disable --now rb-serve
    rm -f ~/.config/systemd/user/rb-serve.service ~/.local/bin/rb-serve
    systemctl --user daemon-reload
