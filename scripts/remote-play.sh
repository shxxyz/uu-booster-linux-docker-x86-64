#!/usr/bin/env bash
# Sourced by the installer and uninstaller. Never use the UU Compose
# project for relay operations, even when COMPOSE_PROJECT_NAME is set.
RELAY_NAME=netease-uu-remote-play

relay_compose() {
    docker compose -p "$RELAY_NAME" --env-file "$ENV_FILE" \
        -f "$PROJECT_DIR/compose.remote-play.yaml" "$@"
}

remove_relay() {
    local owner
    if docker container inspect "$RELAY_NAME" >/dev/null 2>&1; then
        owner="$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$RELAY_NAME")"
        [ "$owner" = "$RELAY_NAME" ] || die "refusing to remove an unrelated container: $RELAY_NAME"
        docker rm -f "$RELAY_NAME" >/dev/null
    fi
}

apply_relay() {
    if [ "$relay_enabled" = false ]; then
        remove_relay
        say "Remote Play relay disabled."
        return
    fi

    # Use only explicit .env values. Shell variables must not override the
    # approved client list or the listening/target IPs during interpolation.
    local key value
    for key in REMOTE_PLAY_LISTEN_IP REMOTE_PLAY_LAN_IP REMOTE_PLAY_PS5_IP REMOTE_PLAY_ALLOWED_IPS; do
        value="$(env_value "$key")"
        [ -n "$value" ] || die "set $key in .env to enable Remote Play"
        export "$key=$value"
    done

    say "Building the optional Remote Play relay..."
    docker build -t "$RELAY_NAME:local" "$PROJECT_DIR/remote-play"
    # Preflight before replacing a working relay. This process opens no ports.
    relay_compose run --rm --no-deps -T remote-play check
    if ! relay_compose up --detach --no-deps --no-build --wait --wait-timeout 30 remote-play; then
        relay_compose logs --tail 20 remote-play >&2 || true
        die "relay failed to start; check tailscale0 and TCP 9295 / UDP 9296, 9297, 9302"
    fi
    say "Remote Play relay is ready. Connect manually to $REMOTE_PLAY_LISTEN_IP."
}
