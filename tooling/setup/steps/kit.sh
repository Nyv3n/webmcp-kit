# Step kit: the gate check stops the setup with its fix-it message before anything is written.
step_kit() {
  sh "$KIT_DIR/tooling/check-kit.sh" "$ROOT" || fail 'fix the kit submodule as described above, then run the setup again'
}
