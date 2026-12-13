# Step images: builds the app image (and in local-oidc mode the development provider image) from pinned
# bases through the task runner's docker target.
function Invoke-StepImages {
  $extra = if ($State.mode -eq 'local-oidc') { @('-Devidp') } else { @() }
  & $Tasks -Root $Root docker @extra
  if ($LASTEXITCODE -ne 0) { Fail 'the image build failed (see above)' }
}
