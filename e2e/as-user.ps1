# Runs a program under Windows as another user of the machine and passes standard input, output and the exit code on.
# The arguments of the program are in AS_USER_ARGUMENTS, because PowerShell would take one with a dash for its own.
param([string]$User, [string]$Password, [string]$Program)
$ErrorActionPreference = 'Stop'
$info = New-Object System.Diagnostics.ProcessStartInfo $Program, $env:AS_USER_ARGUMENTS
$info.UserName = $User
$info.Domain = $env:COMPUTERNAME
$info.Password = ConvertTo-SecureString $Password -AsPlainText -Force
$info.UseShellExecute = $false
$info.WorkingDirectory = "$env:SystemDrive\"
$info.RedirectStandardInput = $info.RedirectStandardOutput = $info.RedirectStandardError = $true
$process = [System.Diagnostics.Process]::Start($info)
$errors = $process.StandardError.ReadToEndAsync()
# A program that is refused may end without reading its input.
try {
    [Console]::OpenStandardInput().CopyTo($process.StandardInput.BaseStream)
    $process.StandardInput.Close()
} catch [System.IO.IOException] { }
$output = $process.StandardOutput.ReadToEnd()
$process.WaitForExit()
[Console]::Out.Write($output)
[Console]::Error.Write($errors.Result)
exit $process.ExitCode
