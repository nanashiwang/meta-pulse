#!/usr/bin/env python3
"""Run the original Go selection, but require every integration case to pass."""
import json
import subprocess
import sys


PLUGIN = 'github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse'
SUITES = {
    'marketplace': (f'{PLUGIN}/marketplace', {
        'TestMySQLReviewLiveSnapshotAndVisibility',
        'TestMySQLConcurrentReplayAndLostResponse',
        'TestMySQLOwnershipRolesIdeasAndFilters',
        'TestMySQLWorkReviewDiscoveryAndHistory',
        'TestMySQLWorkActivityIsolationAndReplay',
        'TestMySQLWorkLegacyMigrationAndMissingPost',
    }),
    'packet-store': (f'{PLUGIN}/events', {
        'TestMySQLNewYearFreezeAtomicAndReplay',
        'TestMySQLNewYearMissedFreezeNeverCreates',
        'TestMySQLNewYearIdentityRechecked',
        'TestMySQLNewYearAdminEligibility',
        'TestMySQLNewYearAdminBindingAndReplay',
        'TestMySQLNewYearReceiptsAcrossMidnight',
        'TestMySQLNewYearPacketLimits',
        'TestMySQLNewYearBudgetAndFailures',
        'TestMySQLNewYearConcurrentFullBudget',
        'TestMySQLNewYearExactLargeIDs',
        'TestMySQLNewYearGreetingWeek',
        'TestMySQLNewYearGreetingConcurrent',
        'TestMySQLNewYearTimestampCutoff',
        'TestMySQLNewYearAllChunksFreezeTogether',
    }),
    'packet-forum': (PLUGIN, {
        'TestMySQLNewYearProjectionToDelivery',
        'TestMySQLNewYearGreetingAndRosterIndependent',
        'TestMySQLNewYearRecoverySkipsBlockedRecipient',
    }),
    'packet-settlement': ('github.com/nanashiwang/meta-pulse/internal/service', {
        'TestMySQLNewYearPacketReceiptReplay',
        'TestMySQLNewYearCommunityGreetingReplay',
    }),
    'creators': (f'{PLUGIN}/creators', {'TestCreatorsMySQL'}),
    'spotlight': (f'{PLUGIN}/spotlight', {'TestSpotlightMySQL'}),
    'search': ('github.com/apache/answer/internal/repo/search_common', {
        'TestMetarSearchFilters', 'TestMetarSearchMySQL',
    }),
}
# Answer's second search package is compiled but has no test files.
CONTENT = ('github.com/apache/answer/internal/service/content', None)


def check(suite, args):
    package, required = SUITES[suite]
    pending = {(package, name) for name in required}
    pending.add((package, None))  # Require the package result, not just individual passes.
    if suite == 'search':
        pending.add(CONTENT)
    try:
        # Never relay test output, driver diagnostics or stderr to the CI log.
        result = subprocess.run(
            ['go', 'test', '-json', *args], stdout=subprocess.PIPE, stderr=subprocess.DEVNULL,
            creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0),
        )
        if result.returncode:
            return f'go test exited with status {result.returncode}'
        for line in result.stdout.splitlines():
            event = json.loads(line)
            action = event['Action']
            key = (event.get('Package'), event.get('Test'))
            if action in ('start', 'run'):
                pending.add(key)
            elif action == 'pass' or (action == 'skip' and suite == 'search' and key == CONTENT):
                pending.discard(key)
            elif action in ('fail', 'build-fail', 'skip'):
                return f'unexpected {action} in go test results'
    except OSError:
        return 'could not run go test'
    except (ValueError, TypeError, KeyError):
        return 'invalid go test JSON'
    if pending:
        missing = sorted(name for name in required if (package, name) in pending)
        return 'missing PASS: ' + ', '.join(missing) if missing else 'incomplete go test results'


if __name__ == '__main__':
    if len(sys.argv) < 3 or sys.argv[1] not in SUITES:
        sys.exit('usage: require_go_tests.py SUITE GO_TEST_ARGS...')
    suite = sys.argv[1]
    error = check(suite, sys.argv[2:])
    if error:
        sys.exit(f'{suite}: {error}')
    print(f'{suite}: all {len(SUITES[suite][1])} required tests passed')
