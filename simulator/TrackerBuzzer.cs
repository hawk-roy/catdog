using System.Media;
using System.Text;

namespace Catdog.TrackerSimulator;

internal sealed class TrackerBuzzer : IDisposable
{
    private const int SampleRate = 16_000;
    private readonly MemoryStream _wave = CreateTone();
    private readonly SoundPlayer _player;

    public TrackerBuzzer()
    {
        _player = new SoundPlayer(_wave);
    }

    public void Play()
    {
        if (!_player.IsLoadCompleted)
        {
            _player.Load();
        }
        _player.Play();
    }

    public void Stop()
    {
        _player.Stop();
    }

    public void Dispose()
    {
        _player.Dispose();
        _wave.Dispose();
    }

    private static MemoryStream CreateTone()
    {
        const int toneSamples = SampleRate * 180 / 1000;
        const int gapSamples = SampleRate * 90 / 1000;
        const int fadeSamples = SampleRate / 100;
        const int totalSamples = 3 * toneSamples + 2 * gapSamples;
        const int dataLength = totalSamples * sizeof(short);

        var wave = new MemoryStream(44 + dataLength);
        using var writer = new BinaryWriter(wave, Encoding.UTF8, leaveOpen: true);
        writer.Write("RIFF"u8);
        writer.Write(36 + dataLength);
        writer.Write("WAVEfmt "u8);
        writer.Write(16);
        writer.Write((short)1); // PCM
        writer.Write((short)1); // Mono
        writer.Write(SampleRate);
        writer.Write(SampleRate * sizeof(short));
        writer.Write((short)sizeof(short));
        writer.Write((short)16);
        writer.Write("data"u8);
        writer.Write(dataLength);

        for (var i = 0; i < totalSamples; i++)
        {
            var offset = i % (toneSamples + gapSamples);
            var volume = Math.Clamp(Math.Min(offset, toneSamples - 1 - offset) / (double)fadeSamples, 0, 1);
            var phase = Math.Tau * 880 * offset / SampleRate;
            writer.Write((short)(9000 * volume * Math.Sin(phase)));
        }

        wave.Position = 0;
        return wave;
    }
}
