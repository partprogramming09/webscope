using System.ComponentModel.DataAnnotations;

namespace Demo.Dtos;

public class BaseOrderDto
{
    [Required]
    public string Customer { get; set; } = "";
}

public class OrderDto : BaseOrderDto
{
    public required decimal Total { get; set; }
    public string? Note { get; set; }
    // public string Ignored { get; set; }
}

public record OrderIn(string Name, int? Qty);
