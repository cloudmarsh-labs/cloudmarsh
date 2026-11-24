package service

import "strings"

// canonicalFlinkFetchDepsFunction is shared by every generated deployment
// template. The marker keeps the PVC cache tied to the configured URL, local
// and file URLs are copied (or reused when the source is already the target),
// and only HTTP(S) URLs are passed to wget.
const canonicalFlinkFetchDepsFunction = `              download_if_missing() {
                target="$1"
                url="$2"
                marker="${target}.url"
                if [ -f "$target" ] && [ -f "$marker" ] && [ "$(cat "$marker")" = "$url" ]; then
                  echo "Reuse cached $(basename "$target")"
                  return 0
                fi
                tmp="${target}.$$.downloading"
                rm -f "$tmp"
                case "$url" in
                  local://*|file://*)
                    source_path="${url#*://}"
                    [ -f "$source_path" ] || { echo "Missing local artifact: $source_path" >&2; exit 1; }
                    if [ "$source_path" = "$target" ]; then
                      echo "Using local artifact $(basename "$target")"
                      printf '%%s' "$url" > "$marker"
                      return 0
                    fi
                    echo "Copying local $(basename "$target")"
                    cp "$source_path" "$tmp"
                    ;;
                  http://*|https://*)
                    echo "Downloading $(basename "$target")"
                    wget -O "$tmp" "$url"
                    ;;
                  *)
                    echo "Unsupported artifact URL (expected local://, file://, http://, or https://): $url" >&2
                    exit 1
                    ;;
                esac
                mv "$tmp" "$target"
                printf '%%s' "$url" > "$marker"
              }
`

// normalizeFlinkDeploymentFetchDepsTemplate upgrades old persisted runtime
// templates that sent every artifact URL to busybox wget. It replaces only
// the fetch helper and preserves the rest of an operator-edited template.
func normalizeFlinkDeploymentFetchDepsTemplate(content string) string {
	if !strings.Contains(content, "download_if_missing() {") ||
		!strings.Contains(content, "wget") || !strings.Contains(content, `"$url"`) {
		return content
	}

	start := strings.Index(content, "              download_if_missing() {")
	if start < 0 {
		return content
	}
	relEnd := strings.Index(content[start:], "\n              }\n")
	if relEnd < 0 {
		return content
	}
	end := start + relEnd + len("\n              }\n")
	return content[:start] + canonicalFlinkFetchDepsFunction + content[end:]
}
