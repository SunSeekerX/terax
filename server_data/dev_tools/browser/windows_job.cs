using System;
using System.ComponentModel;
using System.Diagnostics;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;

public static class OwnedBrowserJob
{
    [StructLayout(LayoutKind.Sequential)]
    struct SecurityAttributes { public int Length; public IntPtr Descriptor; public int Inherit; }
    [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
    struct StartupInfo
    {
        public int Size; public string Reserved; public string Desktop; public string Title;
        public int X; public int Y; public int XSize; public int YSize; public int XChars; public int YChars;
        public int Fill; public int Flags; public short Show; public short ReservedSize;
        public IntPtr ReservedPointer; public IntPtr Input; public IntPtr Output; public IntPtr Error;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct StartupInfoEx { public StartupInfo Startup; public IntPtr Attributes; }
    [StructLayout(LayoutKind.Sequential)]
    struct ProcessInformation { public IntPtr Process; public IntPtr Thread; public uint ProcessId; public uint ThreadId; }
    [StructLayout(LayoutKind.Sequential)]
    struct BasicLimits
    {
        public long ProcessTime; public long JobTime; public uint Flags;
        public UIntPtr MinWorkingSet; public UIntPtr MaxWorkingSet; public uint ActiveProcessLimit;
        public UIntPtr Affinity; public uint Priority; public uint Scheduling;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct IoCounters { public ulong ReadOps; public ulong WriteOps; public ulong OtherOps; public ulong ReadBytes; public ulong WriteBytes; public ulong OtherBytes; }
    [StructLayout(LayoutKind.Sequential)]
    struct ExtendedLimits
    {
        public BasicLimits Basic; public IoCounters Io; public UIntPtr ProcessMemory; public UIntPtr JobMemory;
        public UIntPtr PeakProcessMemory; public UIntPtr PeakJobMemory;
    }
    [StructLayout(LayoutKind.Sequential)]
    struct Accounting
    {
        public long UserTime; public long KernelTime; public long PeriodUserTime; public long PeriodKernelTime;
        public uint PageFaults; public uint TotalProcesses; public uint ActiveProcesses; public uint TerminatedProcesses;
    }
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern IntPtr CreateJobObject(IntPtr attributes, string name);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool SetInformationJobObject(IntPtr job, int infoClass, ref ExtendedLimits limits, int size);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool QueryInformationJobObject(IntPtr job, int infoClass, out Accounting accounting, int size, IntPtr returnedLength);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool InitializeProcThreadAttributeList(IntPtr list, int count, uint flags, ref IntPtr size);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool UpdateProcThreadAttribute(IntPtr list, uint flags, IntPtr attribute, IntPtr value, IntPtr size, IntPtr previous, IntPtr returned);
    [DllImport("kernel32.dll")]
    static extern void DeleteProcThreadAttributeList(IntPtr list);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool TerminateJobObject(IntPtr job, uint code);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern bool CreateProcess(string application, StringBuilder command, IntPtr processAttributes, IntPtr threadAttributes,
        bool inheritHandles, uint flags, IntPtr environment, string directory, ref StartupInfoEx startup, out ProcessInformation process);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern uint ResumeThread(IntPtr thread);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern uint WaitForSingleObject(IntPtr handle, uint milliseconds);
    [DllImport("kernel32.dll", SetLastError = true)]
    static extern bool GetExitCodeProcess(IntPtr process, out uint code);
    [DllImport("kernel32.dll")]
    static extern bool CloseHandle(IntPtr handle);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    static extern IntPtr CreateFile(string name, uint access, uint sharing, ref SecurityAttributes attributes, uint creation, uint flags, IntPtr template);

    static void Check(bool success, string operation)
    {
        if (!success) throw new Win32Exception(Marshal.GetLastWin32Error(), operation);
    }

    // CreateProcess receives argv directly, without cmd.exe or PowerShell expression evaluation.
    static string Quote(string value)
    {
        var result = new StringBuilder("\"");
        int slashes = 0;
        foreach (char character in value)
        {
            if (character == '\\') { slashes++; continue; }
            if (character == '"') result.Append('\\', slashes * 2 + 1);
            else result.Append('\\', slashes);
            result.Append(character);
            slashes = 0;
        }
        return result.Append('\\', slashes * 2).Append('"').ToString();
    }

    static void State(string path, uint rootPid, string reason, int code, int active)
    {
        File.WriteAllText(path, "{\"supervisorPid\":" + Process.GetCurrentProcess().Id + ",\"rootPid\":" + rootPid +
            ",\"reason\":\"" + reason + "\",\"exitCode\":" + code + ",\"activeProcesses\":" + active + "}", new UTF8Encoding(false));
    }

    public static int Run(string executable, string[] arguments, string directory, int timeoutMs, int ownerPid,
        string artifacts, string statePath, string cancelPath)
    {
        IntPtr job = IntPtr.Zero, output = IntPtr.Zero, input = IntPtr.Zero, attributeList = IntPtr.Zero, jobList = IntPtr.Zero;
        var process = new ProcessInformation();
        bool attributesInitialized = false;
        using (var owner = Process.GetProcessById(ownerPid))
        {
            // Open the owner handle before launching children, avoiding PID reuse during monitoring.
            IntPtr ownerHandle = owner.Handle;
            try
            {
                job = CreateJobObject(IntPtr.Zero, null);
                Check(job != IntPtr.Zero, "CreateJobObject");
                var limits = new ExtendedLimits();
                limits.Basic.Flags = 0x2000; // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE; no breakaway.
                Check(SetInformationJobObject(job, 9, ref limits, Marshal.SizeOf(typeof(ExtendedLimits))), "SetInformationJobObject");
                var attributes = new SecurityAttributes { Length = Marshal.SizeOf(typeof(SecurityAttributes)), Inherit = 1 };
                output = CreateFile(Path.Combine(artifacts, "run.log"), 0x40000000, 3, ref attributes, 2, 0x80, IntPtr.Zero);
                Check(output != new IntPtr(-1), "CreateFile run.log");
                input = CreateFile("NUL", 0x80000000, 3, ref attributes, 3, 0x80, IntPtr.Zero);
                Check(input != new IntPtr(-1), "CreateFile NUL");
                IntPtr attributeSize = IntPtr.Zero;
                InitializeProcThreadAttributeList(IntPtr.Zero, 1, 0, ref attributeSize);
                Check(attributeSize != IntPtr.Zero, "InitializeProcThreadAttributeList size");
                attributeList = Marshal.AllocHGlobal(attributeSize);
                Check(InitializeProcThreadAttributeList(attributeList, 1, 0, ref attributeSize), "InitializeProcThreadAttributeList");
                attributesInitialized = true;
                jobList = Marshal.AllocHGlobal(IntPtr.Size);
                Marshal.WriteIntPtr(jobList, job);
                Check(UpdateProcThreadAttribute(attributeList, 0, new IntPtr(0x2000D), jobList, new IntPtr(IntPtr.Size), IntPtr.Zero, IntPtr.Zero), "PROC_THREAD_ATTRIBUTE_JOB_LIST");
                var startup = new StartupInfoEx {
                    Startup = new StartupInfo { Size = Marshal.SizeOf(typeof(StartupInfoEx)), Flags = 0x100, Input = input, Output = output, Error = output },
                    Attributes = attributeList
                };
                var command = new StringBuilder(Quote(executable));
                foreach (string argument in arguments) command.Append(' ').Append(Quote(argument));
                // Atomically assign the suspended root at creation, including supervisor death during startup.
                Check(CreateProcess(executable, command, IntPtr.Zero, IntPtr.Zero, true, 0x08080004, IntPtr.Zero, directory, ref startup, out process), "CreateProcess with job list");
                State(statePath, process.ProcessId, "running", -1, -1);
                Check(ResumeThread(process.Thread) != uint.MaxValue, "ResumeThread");
                var timer = Stopwatch.StartNew();
                string reason;
                int exitCode;
                while (true)
                {
                    uint wait = WaitForSingleObject(process.Process, 100);
                    if (wait == 0)
                    {
                        uint code;
                        Check(GetExitCodeProcess(process.Process, out code), "GetExitCodeProcess");
                        exitCode = unchecked((int)code);
                        reason = exitCode == 0 ? "completed" : "failed";
                        break;
                    }
                    Check(wait == 258, "WaitForSingleObject");
                    if (WaitForSingleObject(ownerHandle, 0) == 0) { reason = "owner_exited"; exitCode = 125; break; }
                    if (File.Exists(cancelPath)) { reason = "cancelled"; exitCode = 130; break; }
                    if (timer.ElapsedMilliseconds >= timeoutMs) { reason = "timeout"; exitCode = 124; break; }
                }
                // Reap remaining descendants even when the root exited before its browser.
                Check(TerminateJobObject(job, (uint)exitCode), "TerminateJobObject");
                var cleanup = Stopwatch.StartNew();
                Accounting accounting;
                do
                {
                    Check(QueryInformationJobObject(job, 1, out accounting, Marshal.SizeOf(typeof(Accounting)), IntPtr.Zero), "QueryInformationJobObject");
                    if (accounting.ActiveProcesses == 0) break;
                    Thread.Sleep(25);
                } while (cleanup.ElapsedMilliseconds < 5000);
                State(statePath, process.ProcessId, reason, exitCode, (int)accounting.ActiveProcesses);
                if (accounting.ActiveProcesses != 0) throw new Exception("Owned process cleanup did not finish within 5 seconds");
                return exitCode;
            }
            finally
            {
                if (job != IntPtr.Zero) CloseHandle(job);
                if (attributesInitialized) DeleteProcThreadAttributeList(attributeList);
                if (attributeList != IntPtr.Zero) Marshal.FreeHGlobal(attributeList);
                if (jobList != IntPtr.Zero) Marshal.FreeHGlobal(jobList);
                if (process.Thread != IntPtr.Zero) CloseHandle(process.Thread);
                if (process.Process != IntPtr.Zero) CloseHandle(process.Process);
                if (input != IntPtr.Zero && input != new IntPtr(-1)) CloseHandle(input);
                if (output != IntPtr.Zero && output != new IntPtr(-1)) CloseHandle(output);
            }
        }
    }
}
