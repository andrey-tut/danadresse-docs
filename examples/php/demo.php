<?php
/**
 * Command-line demo for DanadresseClient.php.
 *
 *   export DANADRESSE_API_KEY=dawa_test_...
 *   php demo.php                                     # runs every demo
 *   php demo.php autocomplete "Rådhuspladsen 1"
 *   php demo.php adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
 *   php demo.php datavask "Strandvejen 100, 2900 Hellerup"
 *   php demo.php reverse 12.5683 55.6761
 *   php demo.php list 2900
 */

declare(strict_types=1);

require __DIR__ . '/DanadresseClient.php';

$client = DanadresseClient::fromEnv();   // exits with a message if the key is unset

$commands = [
    'autocomplete' => function (string $q = 'Rådhuspladsen 1') use ($client): void {
        foreach ($client->autocomplete($q, 5) as $s) {
            printf("%-15s %-50s id=%s\n", $s['type'], $s['forslagstekst'], $s['data']['id'] ?? '');
        }
    },
    'adresse' => function (string $id = '0a3f50ae-b4ee-32b8-e044-0003ba298018') use ($client): void {
        $a = $client->getAdresse($id);
        echo $a['adressebetegnelse'], "\n";
        echo '  adgangsadresse: ', $a['adgangsadresse']['id'], "\n";
    },
    'datavask' => function (string $betegnelse = 'Strandvejen 100, 2900 Hellerup') use ($client): void {
        $res = $client->datavask($betegnelse);
        echo 'kategori: ', $res['kategori'], "\n";
        foreach (array_slice($res['resultater'], 0, 3) as $r) {
            $a = $r['aktueladresse'] ?? $r['adresse'];
            printf("  %s %s, %s %s  id=%s  afstand=%d\n", $a['vejnavn'], $a['husnr'], $a['postnr'],
                $a['postnrnavn'], $a['id'], $r['vaskeresultat']['afstand']);
        }
        if ($res['kategori'] === 'B') {
            echo "  One safe match with small spelling differences: save it with the official text.\n";
        }
        if ($res['kategori'] === 'C') {
            echo "  Uncertain match: let the user pick a candidate before saving.\n";
        }
    },
    'reverse' => function (string $x = '12.5683', string $y = '55.6761') use ($client): void {
        $a = $client->reverse((float) $x, (float) $y);
        echo $a['adressebetegnelse'], '  id=', $a['id'], "\n";
    },
    'list' => function (string $postnr = '2900', string $pages = '2') use ($client): void {
        $n = 0;
        foreach ($client->iterAdresser(['postnr' => $postnr, 'struktur' => 'mini'], 100, (int) $pages) as $a) {
            if (++$n <= 5) {
                echo '  ', $a['betegnelse'] ?? $a['id'], "\n";
            }
        }
        echo "$n addresses read\n";
        echo 'rate limit headers: ', json_encode($client->lastRateLimit), "\n";
    },
];

$cmd = $argv[1] ?? null;
$args = array_slice($argv, 2);

try {
    if ($cmd === null) {
        foreach (['autocomplete', 'adresse', 'datavask', 'reverse'] as $name) {
            echo "== $name\n";
            $commands[$name]();
        }
    } elseif (isset($commands[$cmd])) {
        $commands[$cmd](...$args);
    } else {
        fwrite(STDERR, "Unknown command \"$cmd\". Use one of: " . implode(', ', array_keys($commands)) . "\n");
        exit(2);
    }
} catch (DanadresseException $e) {
    fwrite(STDERR, sprintf("API error %d (%s): %s\n", $e->status, $e->errorCode, $e->getMessage()));
    if ($e->errorCode === 'quota_exceeded' && is_array($e->details)) {
        fwrite(STDERR, sprintf("Refused until %s (%s). Upgrade or change the budget cap: %s\n",
            $e->details['resets_at'] ?? '?', $e->details['reason'] ?? '?', $e->details['upgrade_url'] ?? ''));
    }
    exit(1);
}
