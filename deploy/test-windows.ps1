# Use the real NetTCPIP module once, then inject deterministic routes and answers.
$ErrorActionPreference='Stop'
$null = Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0'
function Get-NetRoute {
    if ($script:scenario -ne 'missing') {
        [pscustomobject]@{ NextHop='192.168.99.1';RouteMetric=3;InterfaceMetric=65 }
        [pscustomobject]@{ NextHop='192.168.10.1';RouteMetric=8;InterfaceMetric=3 }
    }
}
function Read-Host($prompt) {
    if ($script:scenario -ne 'missing' -and $prompt -notmatch '\[192\.168\.10\.1\]') {throw 'Wrong suggested gateway'}
    if (!$script:answers.Count) {throw 'Unexpected prompt'}
    return $script:answers.Dequeue()
}
function ssh {
    if ($args.Count -ne 3 -or $args[0] -ne '-t' -or $args[2] -cne $script:expected) { throw 'Wrong SSH arguments' }
    $script:actual=$args[1]
}
foreach ($guide in 'README.md','README_CN.md') {
    $lines=Get-Content -Encoding UTF8 $guide
    $router=@($lines | Where-Object { $_.StartsWith('(cd ') })
    $pc=@($lines | Where-Object { $_.StartsWith('& {') })
    if ($pc.Count -ne 2) {throw 'Expected two PowerShell commands'}
    for ($i=0;$i -lt 2;$i++) {
        $script:expected=$router[$i]
        $command=[ScriptBlock]::Create($pc[$i])
        foreach ($scenario in 'default','manual','missing','quit') {
            $script:actual=''
            $script:answers=New-Object System.Collections.Queue
            $target='root@192.168.10.1'
            if ($scenario -eq 'quit') { $answers.Enqueue('q'); $target='' }
            elseif ($scenario -eq 'default') { $answers.Enqueue('') }
            else {
                if ($scenario -eq 'missing') { $answers.Enqueue('') }
                $answers.Enqueue('999.8.8.8')
                $answers.Enqueue('10.0.0.3')
                $target='root@10.0.0.3'
            }
            & $command
            if ($actual -ne $target -or $answers.Count) {throw "Unexpected selection in $scenario"}
        }
    }
}
