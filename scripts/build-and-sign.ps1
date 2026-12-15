# PowerShell script to build Go executable and sign it with a self-signed certificate

param(
    [string]$OutputName = "analisa-aluguel.exe",
    [string]$CertName = "AnalisaImovelCert",
    [string]$CertStoreLocation = "Cert:\CurrentUser\My",
    [int]$CertValidityYears = 10
)



# Ensure running as administrator
if (-not ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    Write-Host "This script requires administrator privileges. Please run PowerShell as Administrator." -ForegroundColor Red
    exit 1
}

Write-Host "=== Go Build & Code Sign Script ===" -ForegroundColor Cyan
Write-Host ""

# Step 1: Build the Go executable
Write-Host "Step 1: Building Go executable..." -ForegroundColor Yellow
go build -o $OutputName ./main.go

if ($LASTEXITCODE -eq 0) {
    Write-Host "✓ Build successful: $OutputName" -ForegroundColor Green
} else {
    Write-Host "✗ Build failed!" -ForegroundColor Red
    exit 1
}

Write-Host ""

# Step 2: Check if certificate already exists
Write-Host "Step 2: Checking for existing certificate..." -ForegroundColor Yellow
$cert = Get-ChildItem -Path $CertStoreLocation | Where-Object { $_.Subject -like "*$CertName*" } | Select-Object -First 1

if ($null -eq $cert) {
    Write-Host "No existing certificate found. Creating self-signed certificate..." -ForegroundColor Cyan
    
    # Create self-signed certificate
    $cert = New-SelfSignedCertificate `
        -CertStoreLocation $CertStoreLocation `
        -Subject "CN=$CertName" `
        -FriendlyName $CertName `
        -NotAfter (Get-Date).AddYears($CertValidityYears) `
        -KeyUsage DigitalSignature `
        -Type CodeSigningCert `
        -HashAlgorithm SHA256 `
        -ErrorAction Stop
    
    Write-Host "✓ Self-signed certificate created successfully" -ForegroundColor Green
    Write-Host "  Thumbprint: $($cert.Thumbprint)" -ForegroundColor Gray
} else {
    Write-Host "✓ Found existing certificate" -ForegroundColor Green
    Write-Host "  Subject: $($cert.Subject)" -ForegroundColor Gray
    Write-Host "  Thumbprint: $($cert.Thumbprint)" -ForegroundColor Gray
    Write-Host "  Valid Until: $($cert.NotAfter)" -ForegroundColor Gray
}

Write-Host ""

# Step 3: Trust the certificate
Write-Host "Step 3: Importing certificate into trusted stores..." -ForegroundColor Yellow
$trustedStores = @(
    "Cert:\LocalMachine\Root",
    "Cert:\LocalMachine\TrustedPublisher"
)
$certFile = Join-Path ([System.IO.Path]::GetTempPath()) ("{0}.cer" -f [guid]::NewGuid())

try {
    Export-Certificate -Cert $cert -FilePath $certFile -Type CERT -ErrorAction Stop | Out-Null

    foreach ($store in $trustedStores) {
        $trustedCert = Get-ChildItem -Path $store -ErrorAction Stop |
            Where-Object { $_.Thumbprint -eq $cert.Thumbprint } |
            Select-Object -First 1

        if ($null -eq $trustedCert) {
            Import-Certificate -FilePath $certFile -CertStoreLocation $store -ErrorAction Stop | Out-Null
            Write-Host "✓ Imported certificate into $store" -ForegroundColor Green
        } else {
            Write-Host "✓ Certificate is already trusted in $store" -ForegroundColor Green
        }
    }
} catch {
    Write-Host "✗ Failed to trust certificate: $_" -ForegroundColor Red
    exit 1
} finally {
    if (Test-Path -LiteralPath $certFile) {
        Remove-Item -LiteralPath $certFile -ErrorAction Stop
    }
}

Write-Host ""

# Step 4: Sign the executable
Write-Host "Step 4: Signing executable with certificate..." -ForegroundColor Yellow

try {
    Set-AuthenticodeSignature -FilePath $OutputName -Certificate $cert -HashAlgorithm SHA256 -TimestampServer "http://timestamp.digicert.com" -Force -ErrorAction Stop | Out-Null
    Write-Host "✓ Executable signed successfully" -ForegroundColor Green
    
    # Verify the signature
    $sig = Get-AuthenticodeSignature -FilePath $OutputName
    Write-Host "  Signature Status: $($sig.Status)" -ForegroundColor Gray
    Write-Host "  Signed By: $($sig.SignerCertificate.Subject)" -ForegroundColor Gray
} catch {
    Write-Host "✗ Failed to sign executable: $_" -ForegroundColor Red
    exit 1
}

Write-Host ""
Write-Host "=== All steps completed successfully! ===" -ForegroundColor Green
Write-Host "Executable: $OutputName" -ForegroundColor Cyan
Write-Host ""
Write-Host "You can now run: .\$OutputName" -ForegroundColor Cyan
