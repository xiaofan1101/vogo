#!/usr/bin/env bash
# Run only after test-postgres.sh has initialized the disposable database.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../../../apps/server"

exec python3 - <<'PY'
import json
import os
import re
import subprocess
import sys
from urllib.parse import unquote, urlsplit


def database(env, application):
    url = urlsplit(os.environ.get(env, ""))
    name = unquote(url.path)
    user = unquote(url.username or "")
    port = 5432 if url.port is None else url.port
    if (url.scheme not in ("postgres", "postgresql") or not url.hostname or not port
            or not user or (user == "vogo_app") != application
            or not re.fullmatch(r"/vogo_deleted_test_[A-Za-z0-9_]+", name)
            or len(name) > 64 or name == "/vogo_deleted_test_sqlperf"
            or url.fragment or (url.query and not re.fullmatch(
                r"sslmode=(disable|require|verify-ca|verify-full)", url.query))):
        raise ValueError
    return url.hostname, port, name


try:
    application = database("VOGO_PG_INTEGRATION_DSN", True)
    owner = database("VOGO_PG_PARTITION_CLEANUP_DSN", False)
    redis = urlsplit("//" + os.environ.get("VOGO_REDIS_INTEGRATION_ADDR", ""))
    if (application != owner or os.getenv("VOGO_PG_INTEGRATION_RESET", "0") != "0"
            or not redis.hostname or not redis.port or redis.username is not None
            or redis.path or redis.query or redis.fragment):
        raise ValueError
except ValueError:
    sys.exit("Require vogo_app and a separate cleanup role on the same disposable "
             "vogo_deleted_test_<name> database, a dedicated Redis host:port and no reset.")

os.environ.update(VOGO_RUN_DB_TESTS="1", VOGO_PG_INTEGRATION_RESET="0",
                  VOGO_PG_SECURITY_ASSERT_INITIALIZED="1")


def check(package, *names):
    # An empty -run match and t.Skip both return exit status zero. Require one
    # actual run and pass for each listed test, and reject skipped subtests.
    package = "vogo/internal/" + package
    pattern = "^(" + "|".join(names) + ")$"
    events = {name: [] for name in names}
    command = ["go", "test", "-json", "-mod=readonly", "-p=1", "-count=1", "-run", pattern, package]
    with subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as process:
        for line in process.stdout:
            try:
                event = json.loads(line)
            except (ValueError, UnicodeError):
                continue
            if event.get("Package") != package:
                continue
            test = event.get("Test", "")
            top = test.split("/", 1)[0]
            action = event.get("Action")
            if top in events and (action in ("skip", "fail") or
                                  (test == top and action in ("run", "pass"))):
                events[top].append(action)
        failed = [name for name, seen in events.items() if seen != ["run", "pass"]]
    # Do not print raw test logs or DSNs, including on connection failures.
    if process.returncode or failed:
        sys.exit(f"{package}: restricted-role tests failed, skipped or missing: "
                 + ", ".join(failed or names))
    print(f"{package}: {len(names)} restricted-role tests passed.", flush=True)


check("cmd", "TestReadDatabaseRoleSecurityAgainstInitializedPostgres")
check("service/member",
      "TestMemberChildListsFollowTheMemberDataScopePostgres",
      "TestMemberNoticeTargetsFollowTheMemberDataScopePostgres",
      "TestTenantAlipayNotificationCannotRevokeAnotherTenantsIdentityPostgres",
      "TestMemberSecurityAlertsArePrivatePostgres")
check("service/system", "TestResetUserMfaCannotCrossTenantsPostgres")
check("service/system/attachment",
      "TestSignUrlSignsOnlyTheActorsTenantAttachmentsPostgres",
      "TestResolveLocalDownloadAcceptsOnlyLiveFilesOfTheTokenTenantPostgres")
check("service/system/exporttask",
      "TestExportDownloadRechecksTheExportPermissionPostgres",
      "TestExportDownloadRequiresTheDataScopeItWasBuiltWithPostgres",
      "TestExportTaskActionsAreOwnerScopedPostgres",
      "TestExportDownloadIsLimitedToTheTaskOwnerPostgres",
      "TestTenantExportsRequireEveryPermissionPostgres")
check("service/system/user",
      "TestRoleAssignmentCannotExceedTheOperatorsDataScopePostgres",
      "TestRoleGrantCannotExceedTheOperatorsMenuPermissionsPostgres",
      "TestUserListFiltersRetainTenantIsolationPostgres",
      "TestUserListFiltersRespectDataScopePostgres",
      "TestOnlineKickFollowsDataScopeAndRequiresAnExistingUserPostgres")
check("service/tenant/backup",
      "TestDataExportIsIsolatedBetweenTenantsPostgres",
      "TestDataExportRequiresItsPermissionCodesPostgres",
      "TestDataExportRejectsCallersWithHiddenFieldsPostgres",
      "TestDataExportArchiveContainsTablesAttachmentsAndNoSecretsPostgres")
PY
