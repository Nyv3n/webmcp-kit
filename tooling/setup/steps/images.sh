# Step images: builds the app image (and in local-oidc mode the development provider image) from pinned
# bases through the task runner's docker target.
step_images() {
  if [ "$STATE_MODE" = local-oidc ]; then
    tasks_cmd docker -Devidp || fail 'the image build failed (see above)'
  else
    tasks_cmd docker || fail 'the image build failed (see above)'
  fi
}
