param(
    [Parameter(Mandatory = $true)][string]$Server,
    [Parameter(Mandatory = $true)][string]$UserName
)
$ErrorActionPreference = 'Stop'
$encodedPassword = [Console]::In.ReadLine()
if ([string]::IsNullOrEmpty($encodedPassword)) {
    throw 'RDP password was not provided through stdin.'
}
$password = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($encodedPassword))

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
namespace Srvx {
    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    public struct Credential {
        public UInt32 Flags;
        public UInt32 Type;
        [MarshalAs(UnmanagedType.LPWStr)] public string TargetName;
        [MarshalAs(UnmanagedType.LPWStr)] public string Comment;
        public System.Runtime.InteropServices.ComTypes.FILETIME LastWritten;
        public UInt32 CredentialBlobSize;
        public IntPtr CredentialBlob;
        public UInt32 Persist;
        public UInt32 AttributeCount;
        public IntPtr Attributes;
        public IntPtr TargetAlias;
        [MarshalAs(UnmanagedType.LPWStr)] public string UserName;
    }
    public static class CredentialManager {
        [DllImport("advapi32.dll", EntryPoint = "CredWriteW", SetLastError = true, CharSet = CharSet.Unicode)]
        public static extern bool CredWrite(ref Credential credential, UInt32 flags);
    }
}
'@

$bytes = [Text.Encoding]::Unicode.GetBytes($password)
if ($bytes.Length -gt 2560) { throw 'RDP password is too long for Credential Manager.' }
$blob = [Runtime.InteropServices.Marshal]::AllocHGlobal($bytes.Length)
try {
    [Runtime.InteropServices.Marshal]::Copy($bytes, 0, $blob, $bytes.Length)
    $credential = New-Object Srvx.Credential
    $credential.Type = 1 # CRED_TYPE_GENERIC
    $credential.TargetName = 'TERMSRV/' + $Server
    $credential.CredentialBlobSize = $bytes.Length
    $credential.CredentialBlob = $blob
    $credential.Persist = 2 # CRED_PERSIST_LOCAL_MACHINE
    $credential.UserName = $UserName
    if (-not [Srvx.CredentialManager]::CredWrite([ref]$credential, 0)) {
        $code = [Runtime.InteropServices.Marshal]::GetLastWin32Error()
        throw (New-Object ComponentModel.Win32Exception($code))
    }
    Write-Host ('RDP credentials saved for ' + $Server + ' in Windows Credential Manager.')
} finally {
    [Array]::Clear($bytes, 0, $bytes.Length)
    $zero = New-Object byte[] $bytes.Length
    [Runtime.InteropServices.Marshal]::Copy($zero, 0, $blob, $zero.Length)
    [Runtime.InteropServices.Marshal]::FreeHGlobal($blob)
}
