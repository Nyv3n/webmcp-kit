# Step kit: the gate check stops the setup with its fix-it message before anything is written.
function Invoke-StepKit {
  & (Join-Path $KitDir 'tooling/check-kit.ps1') -Root $Root
  if ($LASTEXITCODE -ne 0) { Fail 'fix the kit submodule as described above, then run the setup again' }
}
