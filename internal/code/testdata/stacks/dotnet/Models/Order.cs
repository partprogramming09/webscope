using System.ComponentModel.DataAnnotations.Schema;

namespace Demo.Models;

[Table("orders")]
public class Order
{
    public int Id { get; set; }
    public decimal Total { get; set; }
}
