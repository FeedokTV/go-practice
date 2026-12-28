ok=0; fail=0
end=$(( $(date +%s) + 90 ))
while [ $(date +%s) -lt $end ]; do
  if body=$(curl -sS --fail --max-time 5 http://test-app:8080/version); then
    ok=$((ok+1)); echo "$(date +%T) $body"
  else
    fail=$((fail+1)); echo "$(date +%T) FAIL"
  fi
  sleep 0.1
done
echo "ok=$ok fail=$fail"